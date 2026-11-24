package app

import (
	"encoding/json"
	"strings"
	"time"

	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

// ObserveTurn receives progress synchronously, in turn order. Returning an
// error stops the turn; an already recorded action is not rolled back.
type ObserveTurn func(TurnEvent) error

// TurnEvent is the public progress of a turn, not a session journal record.
// Model continuation items and raw approval payloads are not exposed.
type TurnEvent struct {
	ID, SessionID, TaskID, Parent string
	Sequence                      uint64
	Timestamp                     time.Time
	Type                          string
	Delta                         string
	Approval                      *ApprovalPreview
	ApprovalDecision              *agent.Decision
	Response                      *agent.ModelResponse
	ToolCall                      *agent.Call
	ToolResult                    *agent.ToolResult
	Outcome                       *agent.Outcome
	details                       json.RawMessage
}

type ApprovalPreview struct {
	CallID string
	Tool   string
	Title  string
}

// Details holds supplementary metadata for events without a typed payload.
func (e TurnEvent) Details() json.RawMessage { return append(json.RawMessage(nil), e.details...) }

func isTurnProgress(kind string) bool {
	// Report nested approval progress, but leave scripts and traces in their private store.
	return !strings.HasPrefix(kind, "code.") || kind == "code.approval.requested" || kind == "code.approval.decided"
}

func turnEvent(record session.Event, data any) TurnEvent {
	e := TurnEvent{ID: record.ID, SessionID: record.SessionID, TaskID: record.TaskID,
		Parent: record.Parent, Sequence: record.Sequence, Timestamp: record.Timestamp, Type: record.Type, details: record.Data}
	if e.Type == "model.delta" {
		var delta struct{ Text string }
		_ = json.Unmarshal(record.Data, &delta)
		e.Delta = delta.Text
	}
	switch value := data.(type) {
	case agent.ApprovalRequest:
		e.Approval = &ApprovalPreview{value.Call.ID, value.Call.Name, value.Title}
		e.details = nil
	case agent.ApprovalDecision:
		e.ApprovalDecision = &value.Decision
		e.details = nil
	case agent.Outcome:
		e.Outcome = &value
		e.details = nil
	case *agent.ModelResponse:
		public := *value
		public.Message.Items = nil
		for _, item := range value.Message.Items {
			if len(item.Continuation) == 0 {
				public.Message.Items = append(public.Message.Items, item)
			}
		}
		// Give observers a snapshot, not pointers into the active model history.
		encoded, _ := json.Marshal(public)
		e.Response = new(agent.ModelResponse)
		_ = json.Unmarshal(encoded, e.Response)
		e.details = nil
	case agent.Call:
		e.ToolCall = &value
	case agent.Message:
		if value.Result != nil {
			var message agent.Message
			_ = json.Unmarshal(record.Data, &message)
			e.ToolResult = message.Result
		}
	}
	return e
}
