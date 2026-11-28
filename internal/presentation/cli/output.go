package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

type presentation struct {
	format         string
	stdout, stderr io.Writer
	chatGPTPlan    bool
}

func (p presentation) emit(event app.TurnEvent) error {
	if strings.HasPrefix(event.Type, "code.") {
		return nil // Legacy JSONL does not include records from the private trace.
	}
	if result := event.ToolResult; result != nil && result.Code != nil {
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
	if result := event.ToolResult; result != nil && result.Error == "" && result.Edit != nil && p.format != "jsonl" {
		w := p.stdout
		if p.format == "json" {
			w = p.stderr
		}
		edit := result.Edit
		if _, err := fmt.Fprintf(w, "Completed edit (%s): %s\n- %s\n+ %s\n", edit.Authorization, strconv.QuoteToASCII(edit.Path), strconv.QuoteToASCII(edit.Before), strconv.QuoteToASCII(edit.After)); err != nil {
			return err
		}
	}
	if response := event.Response; response != nil && p.chatGPTPlan && response.Quota != nil && p.format != "jsonl" {
		if err := reportPlanUsage(p.stderr, response); err != nil {
			return err
		}
	}
	switch p.format {
	case "jsonl":
		return json.NewEncoder(p.stdout).Encode(struct {
			Version   int       `json:"schema_version"`
			ID        string    `json:"id"`
			SessionID string    `json:"session_id"`
			TaskID    string    `json:"task_id,omitempty"`
			Sequence  uint64    `json:"seq"`
			Timestamp time.Time `json:"timestamp"`
			Type      string    `json:"type"`
			Parent    string    `json:"parent,omitempty"`
			Data      any       `json:"data"`
		}{1, event.ID, event.SessionID, event.TaskID, event.Sequence, event.Timestamp, event.Type, event.Parent, jsonlTurnData(event)})
	case "text":
		switch event.Type {
		case "model.delta":
			_, err := fmt.Fprint(p.stdout, terminalText(event.Delta))
			return err
		case "tool.started":
			_, err := fmt.Fprintf(p.stdout, "\n[tool %q started]\n", event.ToolCall.Name)
			return err
		case "tool.completed":
			result := event.ToolResult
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

func jsonlTurnData(event app.TurnEvent) any {
	switch {
	case event.Approval != nil:
		return struct {
			CallID string `json:"call_id"`
			Tool   string `json:"tool"`
			Title  string `json:"title"`
		}{event.Approval.CallID, event.Approval.Tool, event.Approval.Title}
	case event.ApprovalDecision != nil:
		return struct {
			Decision agent.Decision `json:"decision"`
		}{*event.ApprovalDecision}
	case event.Response != nil:
		return event.Response
	case event.Outcome != nil:
		return event.Outcome
	default:
		return event.Details()
	}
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
func terminalText(text string) string { return textsafe.TerminalText(text) }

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

func (p presentation) finish(event app.TurnEvent, outcome agent.Outcome) error {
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
		return p.emit(event)
	default:
		_, err := fmt.Fprintf(p.stdout, "\n[%s; session_id: %s]\n", outcome.Status, event.SessionID)
		return err
	}
}
