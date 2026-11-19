package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
)

type presentation struct {
	format         string
	stdout, stderr io.Writer
}

func (p presentation) emit(event session.Event, data any) error {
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

func (p presentation) idle(sessionID string) error {
	if p.format == "text" {
		return nil // The interactive session line is already on stderr.
	}
	return json.NewEncoder(p.stdout).Encode(struct {
		Type      string `json:"type"`
		Status    string `json:"status"`
		SessionID string `json:"session_id"`
	}{"session.idle", "idle", sessionID})
}

func (p presentation) finish(event *session.Event, outcome agent.Outcome) error {
	if outcome.Error != "" {
		fmt.Fprintln(p.stderr, outcome.Error)
	}
	if event == nil {
		event = &session.Event{Version: 1, Type: "task.finished", Timestamp: time.Now().UTC()}
	}
	switch p.format {
	case "json":
		return json.NewEncoder(p.stdout).Encode(struct {
			SessionID string `json:"session_id"`
			agent.Outcome
		}{event.SessionID, outcome})
	case "jsonl":
		event.Data, _ = json.Marshal(outcome)
		return p.emit(*event, outcome)
	default:
		_, err := fmt.Fprintf(p.stdout, "\n[%s; session_id: %s]\n", outcome.Status, event.SessionID)
		return err
	}
}
