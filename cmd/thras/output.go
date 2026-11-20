package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
)

type presentation struct {
	format         string
	stdout, stderr io.Writer
	chatGPTPlan    bool
}

func (p presentation) emit(event session.Event, data any) error {
	if message, ok := data.(agent.Message); ok && message.Result != nil && message.Result.Code != nil {
		result := message.Result
		if result.Code.Status == "unavailable" {
			if _, err := fmt.Fprintln(p.stderr, "Code Mode unavailable; direct tools remain available:", terminalText(result.Error)); err != nil {
				return err
			}
		}
		if p.format != "jsonl" {
			w := p.stdout
			if p.format == "json" {
				w = p.stderr
			}
			_, err := fmt.Fprintf(w, "[Code Mode %s; trace_id: %s; completed edits: %v; unknown calls: %v]\n",
				result.Code.Status, result.Code.TraceID, result.Code.CompletedEdits, result.Code.UnknownCalls)
			return err
		}
	}
	if response, ok := data.(*agent.ModelResponse); ok && p.chatGPTPlan && response.Quota != nil && p.format != "jsonl" {
		if err := reportPlanUsage(p.stderr, response); err != nil {
			return err
		}
	}
	switch p.format {
	case "jsonl":
		if response, ok := data.(*agent.ModelResponse); ok {
			// Opaque continuation data is only for the private session log.
			public := *response
			public.Message.Items = nil
			for _, item := range response.Message.Items {
				if len(item.Continuation) == 0 {
					public.Message.Items = append(public.Message.Items, item)
				}
			}
			event.Data, _ = json.Marshal(public)
		}
		if request, ok := data.(agent.ApprovalRequest); ok {
			event.Data, _ = json.Marshal(struct {
				CallID string `json:"call_id"`
				Tool   string `json:"tool"`
				Title  string `json:"title"`
			}{request.Call.ID, request.Call.Name, request.Title})
		}
		return json.NewEncoder(p.stdout).Encode(event)
	case "text":
		switch event.Type {
		case "model.delta":
			var delta struct{ Text string }
			if err := json.Unmarshal(event.Data, &delta); err != nil {
				return err
			}
			_, err := fmt.Fprint(p.stdout, terminalText(delta.Text))
			return err
		case "tool.started":
			_, err := fmt.Fprintf(p.stdout, "\n[tool %q started]\n", data.(agent.Call).Name)
			return err
		case "tool.completed":
			result := data.(agent.Message).Result
			if result.Check != nil {
				return p.projectCheck(*result)
			}
			status := "completed"
			if result.Error != "" {
				status = "rejected or failed"
			}
			_, err := fmt.Fprintf(p.stdout, "[tool %s]\n", status)
			return err
		}
	}
	return nil
}

func reportPlanUsage(w io.Writer, response *agent.ModelResponse) error {
	var fields []string
	if u := response.Usage; u != nil {
		for _, field := range []struct {
			name  string
			value *int64
		}{
			{"input", u.InputTokens}, {"output", u.OutputTokens}, {"total", u.TotalTokens},
			{"cached", u.CachedTokens}, {"cache_write", u.CacheWriteTokens}, {"reasoning", u.ReasoningTokens},
		} {
			if field.value != nil {
				fields = append(fields, field.name+"="+strconv.FormatInt(*field.value, 10))
			}
		}
	}
	if len(fields) == 0 {
		fields = []string{"unknown"}
	}
	_, err := fmt.Fprintf(w, "[ChatGPT plan · provider-reported token usage: %s · quota: %s]\n", strings.Join(fields, ", "), response.Quota.Remaining)
	return err
}

// Render untrusted model text without letting it reposition the cursor or
// change terminal state, even when an escape sequence spans multiple deltas.
func terminalText(text string) string {
	var safe strings.Builder
	for _, r := range text {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			quoted := strconv.QuoteRuneToASCII(r)
			safe.WriteString(quoted[1 : len(quoted)-1])
		} else {
			safe.WriteRune(r)
		}
	}
	return safe.String()
}

func (p presentation) projectCheck(result agent.ToolResult) error {
	check := result.Check
	status := check.Status
	if check.ExitCode != nil {
		status += fmt.Sprintf("; exit code %d", *check.ExitCode)
	}
	if check.Signal != "" {
		status += "; signal " + check.Signal
	}
	if result.Truncated {
		status += "; output truncated"
	}
	text := "[project check: " + status + "]\n"
	if check.RunID != "" {
		text += "[check run ID: " + check.RunID + "]\n"
	}
	if result.Error != "" {
		text += result.Error + "\n"
	}
	if result.Content != "" {
		// Check output is untrusted terminal data even for a trusted project.
		text += strconv.QuoteToASCII(result.Content) + "\n"
	}
	_, err := fmt.Fprint(p.stdout, text)
	return err
}

// CLI statuses aren't trace events and do not claim event IDs or sequence numbers.
type cliStatus struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id,omitempty"`
	Status    string `json:"status"`
	Phase     string `json:"phase,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (p presentation) status(status cliStatus) error {
	if p.format == "text" {
		return nil // CLI diagnostics and the interactive session ID are on stderr.
	}
	return json.NewEncoder(p.stdout).Encode(status)
}

func (p presentation) fail(phase, sessionID, message string) int {
	fmt.Fprintln(p.stderr, message)
	if err := p.status(cliStatus{Type: "cli.error", SessionID: sessionID, Status: "failed", Phase: phase, Error: message}); err != nil {
		fmt.Fprintln(p.stderr, "could not write CLI output")
	}
	return 1
}

func (p presentation) finish(event session.Event, outcome agent.Outcome) error {
	if outcome.Error != "" {
		fmt.Fprintln(p.stderr, outcome.Error)
	}
	switch p.format {
	case "json":
		return json.NewEncoder(p.stdout).Encode(struct {
			SessionID string `json:"session_id"`
			agent.Outcome
		}{event.SessionID, outcome})
	case "jsonl":
		return p.emit(event, outcome)
	default:
		_, err := fmt.Fprintf(p.stdout, "\n[%s; session_id: %s]\n", outcome.Status, event.SessionID)
		return err
	}
}
