package session

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/usecase/agent"
)

type CodeTrace struct {
	TraceID  string            `json:"trace_id"`
	ScriptID string            `json:"script_id"`
	Source   string            `json:"source"`
	Status   string            `json:"status"`
	Calls    []CodeCall        `json:"calls"`
	Result   *agent.ToolResult `json:"result,omitempty"`
}

type CodeCall struct {
	Number   int               `json:"number"`
	Call     agent.Call        `json:"call"`
	Approval agent.Decision    `json:"approval,omitempty"`
	Outcome  string            `json:"outcome"`
	Result   *agent.ToolResult `json:"result,omitempty"`
}

var missingTrace = errors.New("Code Mode trace not found")

func (l *Log) SavedScript(id string) (string, bool) {
	for _, e := range l.events[1:] {
		if e.ID == id && e.Type == "code.saved" {
			var source string
			err := json.Unmarshal(e.Data, &source)
			return source, err == nil && source != ""
		}
	}
	return "", false
}

func (l *Log) CodeTrace(id string) (CodeTrace, error) {
	trace, err := l.codeTrace(id)
	if err != nil {
		return CodeTrace{}, err
	}
	return trace.withSource(l)
}

// codeTrace correlates execution records without loading saved source.
func (l *Log) codeTrace(id string) (CodeTrace, error) {
	trace := CodeTrace{TraceID: id, Status: "unknown", Calls: []CodeCall{}}
	refs := make(map[string]int)
	for _, e := range l.events[1:] {
		if e.ID == id {
			if e.Type != "code.run" || json.Unmarshal(e.Data, &trace.ScriptID) != nil {
				return CodeTrace{}, missingTrace
			}
			continue
		}
		if trace.ScriptID == "" {
			continue
		}
		if e.Parent == id {
			switch e.Type {
			case "code.call":
				var call agent.Call
				if json.Unmarshal(e.Data, &call) != nil {
					return CodeTrace{}, invalidLog
				}
				refs[e.ID] = len(trace.Calls)
				trace.Calls = append(trace.Calls, CodeCall{Number: len(trace.Calls) + 1, Call: call, Outcome: "not_started"})
			case "code.finished":
				if json.Unmarshal(e.Data, &trace.Result) != nil || trace.Result == nil || trace.Result.Code == nil {
					return CodeTrace{}, invalidLog
				}
				trace.Status = trace.Result.Code.Status
				return trace, nil
			}
			continue
		}
		idx, nested := refs[e.Parent]
		if !nested {
			continue
		}
		call := &trace.Calls[idx]
		switch e.Type {
		case "code.approval.requested":
		case "code.approval.decided":
			var data struct{ Decision agent.Decision }
			if json.Unmarshal(e.Data, &data) != nil {
				return CodeTrace{}, invalidLog
			}
			call.Approval = data.Decision
		case "code.tool.started":
			call.Outcome = "unknown"
		case "code.tool.completed":
			var message agent.Message
			if json.Unmarshal(e.Data, &message) != nil || message.Result == nil {
				return CodeTrace{}, invalidLog
			}
			call.Result = message.Result
			switch {
			case call.Approval != "" && call.Approval != agent.Approved:
				call.Outcome = string(call.Approval)
			case call.Result.Error == "" || call.Result.Check != nil:
				// A failed check can still have a successfully retrieved log.
				call.Outcome = "completed"
			case call.Outcome == "unknown":
				call.Outcome = "failed"
			default:
				call.Outcome = "denied"
			}
		default:
			continue
		}
		refs[e.ID] = idx
	}
	if trace.ScriptID == "" {
		return CodeTrace{}, missingTrace
	}
	return trace, nil
}

func (t CodeTrace) withSource(l *Log) (CodeTrace, error) {
	var ok bool
	t.Source, ok = l.SavedScript(t.ScriptID)
	if !ok {
		return CodeTrace{}, missingTrace
	}
	return t, nil
}

// InspectCodeTrace is local-only and never opens a provider or workspace tool.
func InspectCodeTrace(id string) (CodeTrace, error) {
	sessionID, seq, ok := strings.Cut(id, ":")
	n, err := strconv.ParseUint(seq, 10, 64)
	if !ok || !validID.MatchString(sessionID) || err != nil || n == 0 || strconv.FormatUint(n, 10) != seq {
		return CodeTrace{}, errors.New("trace ID must be a session ID followed by : and a positive sequence number")
	}
	dir, err := sessionDir(nil, false)
	if err != nil {
		return CodeTrace{}, err
	}
	l, err := openLogFile(filepath.Join(dir, sessionID), sessionID, unix.O_RDONLY, false)
	if err != nil {
		return CodeTrace{}, err
	}
	defer l.Close()
	// Inspection can show the valid prefix of an active or interrupted log.
	// Resume still refuses to append to a log with an incomplete final line.
	if err := l.load(true); err != nil {
		return CodeTrace{}, err
	}
	return l.CodeTrace(id)
}
