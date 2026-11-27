package session

import (
	"encoding/json"
	"strings"

	"thrasymedes/internal/usecase/agent"
)

type summaryTool struct {
	CompactionEvidence
	Preview string `json:"preview,omitempty"`
}

type summarySource struct {
	Event string        `json:"event"`
	Text  string        `json:"assistant_text,omitempty"`
	Tools []summaryTool `json:"tool_results,omitempty"`
}

func (l *EvidenceView) summaryRequest(s *compactionState, eligible []*round, budget agent.ContextBudget, redact func(string) string, retry bool) ([]*round, agent.ModelRequest, string) {
	limit := min(maxSummaryInput, budget.HardLimit())
	output := maxSummaryTokens
	if budget.OutputReserve > 0 {
		output = min(output, budget.OutputReserve)
	}
	request := agent.ModelRequest{Instructions: summaryInstructions, MaxOutputTokens: output}
	// Never send callable or opaque continuation data. For the retry, old
	// verbose outputs are represented only by the retained references and facts.
	for n := len(eligible); n > 0; n-- {
		group := eligible[:n]
		rows := l.evidenceFor(group)
		for _, preview := range []int{1536, 384, 0} {
			if retry && preview != 0 {
				continue
			}
			input := struct {
				Previous *summarySource  `json:"previous_summary,omitempty"`
				Sources  []summarySource `json:"sources"`
			}{}
			if prior := s.latest(); prior != nil {
				data, _ := json.Marshal(prior.Summary)
				input.Previous = &summarySource{Event: prior.ID, Text: safePreview(string(data), maxSummaryOutput, redact)}
			}
			i := 0
			for _, r := range group {
				source := summarySource{Event: r.id}
				var text strings.Builder
				for _, item := range r.message.Items {
					text.WriteString(item.Text)
					text.WriteString(item.Refusal)
				}
				textLimit := 1024
				if retry {
					textLimit = 256
				}
				source.Text = safePreview(text.String(), textLimit, redact)
				for _, a := range r.orderedAttempts() {
					row := summaryTool{CompactionEvidence: rows[i]}
					if preview > 0 && a.result.Code == nil {
						row.Preview = safePreview(a.result.Content+a.result.Error, preview, redact)
					}
					source.Tools = append(source.Tools, row)
					i++
				}
				input.Sources = append(input.Sources, source)
			}
			data, _ := json.Marshal(input)
			request.History = []agent.Message{{Role: "user", Text: string(data)}}
			if agent.EstimateInput(request) <= limit {
				return group, request, requestHash(request)
			}
		}
	}
	return nil, agent.ModelRequest{}, ""
}

// The boolean distinguishes new sources from the previous checkpoint; a rollup
// must cite at least one source from newly eligible history.
func allowedSources(group []*round, prior *CompactionCheckpoint) map[string]bool {
	allowed := make(map[string]bool)
	if prior != nil {
		allowed[prior.ID] = false
	}
	for _, r := range group {
		allowed[r.id] = true
		for _, a := range r.orderedAttempts() {
			allowed[a.completed] = true
		}
	}
	return allowed
}

func (s CompactionSummary) valid(allowed map[string]bool) bool {
	if strings.TrimSpace(s.Objective) == "" || len(s.Objective) > 512 || len(s.NextAction) > 512 || len(s.SourceEvents) == 0 || len(s.SourceEvents) > 16 {
		return false
	}
	for _, fields := range [][]string{s.Constraints, s.Decisions, s.OpenQuestions} {
		if len(fields) > 8 {
			return false
		}
		for _, field := range fields {
			if strings.TrimSpace(field) == "" || len(field) > 384 {
				return false
			}
		}
	}
	seen := make(map[string]bool, len(s.SourceEvents))
	hasNew := false
	for _, id := range s.SourceEvents {
		fresh, ok := allowed[id]
		if !ok || seen[id] {
			return false
		}
		seen[id], hasNew = true, hasNew || fresh
	}
	data, err := json.Marshal(s)
	return hasNew && err == nil && len(data) <= maxSummaryOutput
}

func parseCompactionSummary(response *agent.ModelResponse, allowed map[string]bool, redact func(string) string) (CompactionSummary, bool) {
	var summary CompactionSummary
	if response == nil || response.StopReason != "final" || response.Message.Role != "assistant" || response.ErrorCode != "" {
		return summary, false
	}
	var raw strings.Builder
	raw.WriteString(response.Message.Text)
	for _, item := range response.Message.Items {
		if item.Call != nil || item.Refusal != "" || raw.Len()+len(item.Text) > maxSummaryOutput {
			return summary, false
		}
		raw.WriteString(item.Text)
	}
	if raw.Len() > maxSummaryOutput || !uniqueSummaryFields(raw.String()) {
		return summary, false
	}
	decoder := json.NewDecoder(strings.NewReader(raw.String()))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&summary) != nil || !summary.valid(allowed) {
		return summary, false
	}
	if redact != nil {
		for _, fields := range [][]string{{summary.Objective, summary.NextAction}, summary.Constraints, summary.Decisions, summary.OpenQuestions} {
			for _, field := range fields {
				if field != redact(field) {
					return summary, false
				}
			}
		}
	}
	return summary, true
}

func uniqueSummaryFields(text string) bool {
	if !json.Valid([]byte(text)) {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(text))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return false
		}
		switch key {
		case "objective", "constraints", "decisions", "open_questions", "next_action", "source_events":
		default:
			return false
		}
		seen[key] = true
		var field json.RawMessage
		if dec.Decode(&field) != nil {
			return false
		}
	}
	return true
}
