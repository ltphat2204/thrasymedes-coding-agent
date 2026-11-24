package session

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"

	"thrasymedes/internal/usecase/agent"
)

var errEvidenceUnavailable = errors.New("retained evidence not found for that reference in this session")

// EvidenceDocument projects one retained result or trace from this open log.
// The caller cannot select a journal, a file, or arbitrary event data.
func (l *Log) EvidenceDocument(ref string, redact func(string) string) (kind string, doc []byte, err error) {
	id, seq, ok := strings.Cut(ref, ":")
	if !ok || id != l.ID {
		return "", nil, errEvidenceUnavailable
	}
	n, err := strconv.ParseUint(seq, 10, 64)
	if err != nil || n == 0 || ref != l.eventID(n) {
		return "", nil, errEvidenceUnavailable
	}
	i := sort.Search(len(l.events), func(i int) bool { return l.events[i].Sequence >= n })
	if i == len(l.events) || l.events[i].ID != ref {
		return "", nil, errEvidenceUnavailable
	}
	e := l.events[i]
	var projected any
	switch e.Type {
	case "tool.completed", "code.tool.completed":
		var message agent.Message
		if json.Unmarshal(e.Data, &message) != nil || message.Role != "tool" || message.Result == nil {
			return "", nil, errEvidenceUnavailable
		}
		kind, projected = "tool_result", projectResult(message.Result, redact)
	case "tool.started":
		result, err := l.CompletedCheckLog(ref)
		if err != nil {
			return "", nil, errEvidenceUnavailable
		}
		kind, projected = "check", projectResult(&result, redact)
	case "code.run":
		trace, err := l.codeTrace(ref)
		if err != nil {
			return "", nil, errEvidenceUnavailable
		}
		kind, projected = "trace", projectTrace(trace, redact)
	default:
		return "", nil, errEvidenceUnavailable
	}
	doc, err = json.Marshal(projected)
	return kind, doc, err
}

// These projections deliberately never serialize call arguments, approval
// records, saved scripts, or a model message (including its continuation).
type evidenceResult struct {
	Content   string              `json:"content,omitempty"`
	Truncated bool                `json:"truncated,omitempty"`
	Error     string              `json:"error,omitempty"`
	Check     *agent.CheckResult  `json:"check,omitempty"`
	Code      *evidenceCode       `json:"code,omitempty"`
	Page      *agent.EvidencePage `json:"evidence,omitempty"`
}

type evidenceCode struct {
	TraceID        string `json:"trace_id"`
	Status         string `json:"status"`
	CompletedEdits []int  `json:"completed_edits,omitempty"`
	UnknownCalls   []int  `json:"unknown_calls,omitempty"`
}

func projectResult(result *agent.ToolResult, redact func(string) string) *evidenceResult {
	if result == nil {
		return nil
	}
	out := &evidenceResult{Content: redact(result.Content), Truncated: result.Truncated, Error: redact(result.Error), Page: result.Evidence}
	if result.Check != nil {
		check := *result.Check
		check.Status, check.Signal = redact(check.Status), redact(check.Signal)
		out.Check = &check
	}
	if c := result.Code; c != nil {
		out.Code = &evidenceCode{c.TraceID, redact(c.Status), c.CompletedEdits, c.UnknownCalls}
	}
	return out
}

type evidenceTraceCall struct {
	Number  int             `json:"number"`
	Tool    string          `json:"tool,omitempty"`
	Outcome string          `json:"outcome"`
	Result  *evidenceResult `json:"result,omitempty"`
}

func projectTrace(trace CodeTrace, redact func(string) string) any {
	calls := make([]evidenceTraceCall, 0, len(trace.Calls))
	for _, call := range trace.Calls {
		name := ""
		switch call.Call.Name {
		case "read_file", "edit_file", "read_check_log":
			name = call.Call.Name
		}
		calls = append(calls, evidenceTraceCall{call.Number, name, call.Outcome, projectResult(call.Result, redact)})
	}
	return struct {
		Status string              `json:"status"`
		Calls  []evidenceTraceCall `json:"calls"`
		Result *evidenceResult     `json:"result,omitempty"`
	}{redact(trace.Status), calls, projectResult(trace.Result, redact)}
}
