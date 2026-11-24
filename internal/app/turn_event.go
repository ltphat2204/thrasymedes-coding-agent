package app

import (
	"encoding/json"
	"time"

	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

// ObserveTurn receives progress synchronously, in turn order. Returning an
// error stops the turn; an already recorded action is not rolled back.
type ObserveTurn func(TurnEvent) error

// TurnEvent is the public progress of a turn, not a session journal record.
// Model continuation state and approval arguments are never exposed here.
type TurnEvent struct {
	ID, SessionID, TaskID, Parent string
	Sequence                      uint64
	Timestamp                     time.Time
	Type                          string
	Delta                         string
	Approval                      *ApprovalPreview
	Response                      *agent.ModelResponse
	ToolCall                      *agent.Call
	ToolResult                    *agent.ToolResult
	wireData                      json.RawMessage
}

type ApprovalPreview struct {
	CallID string `json:"call_id"`
	Tool   string `json:"tool"`
	Title  string `json:"title"`
}

// CLIData retains the payload schema of the existing JSONL presentation for
// older automation. New callers should use the typed progress fields instead.
func (e TurnEvent) CLIData() json.RawMessage { return append(json.RawMessage(nil), e.wireData...) }

func turnEvent(record session.Event, data any) TurnEvent {
	e := TurnEvent{ID: record.ID, SessionID: record.SessionID, TaskID: record.TaskID,
		Parent: record.Parent, Sequence: record.Sequence, Timestamp: record.Timestamp, Type: record.Type, wireData: record.Data}
	if e.Type == "model.delta" {
		var delta struct{ Text string }
		_ = json.Unmarshal(record.Data, &delta)
		e.Delta = delta.Text
	}
	switch value := data.(type) {
	case agent.ApprovalRequest:
		e.Approval = &ApprovalPreview{value.Call.ID, value.Call.Name, value.Title}
		e.wireData, _ = json.Marshal(e.Approval)
	case *agent.ModelResponse:
		public := *value
		public.Message.Items = nil
		for _, item := range value.Message.Items {
			if len(item.Continuation) == 0 {
				public.Message.Items = append(public.Message.Items, item)
			}
		}
		e.wireData, _ = json.Marshal(public)
		// Give observers a snapshot, not pointers into the active model history.
		e.Response = new(agent.ModelResponse)
		_ = json.Unmarshal(e.wireData, e.Response)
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
