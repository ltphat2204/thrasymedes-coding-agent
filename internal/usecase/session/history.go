package session

import (
	"encoding/json"
	"fmt"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
)

type Unknown = values.Unknown

type attempt struct {
	call                     agent.Call
	request, decision, start string
	authorization            string
	completed                string
	approved                 bool
	result                   *agent.ToolResult
}

type round struct {
	id, stop string
	message  agent.Message
	calls    map[string]*attempt
}

type reference struct {
	round   *round
	attempt *attempt
}

// History projects durable events to conversation context. Its return values
// are data only; only a new provider response in agent.Turn can request tools.
func (l *EvidenceView) History() ([]agent.Message, []Unknown, error) {
	messages, unknown, err := l.replay(newCompactionState())
	if err != nil {
		return nil, nil, err
	}
	return messages, unknown, nil
}

func (l *EvidenceView) replay(state *compactionState) ([]agent.Message, []Unknown, error) {
	var starts []*attempt
	nestedStarts := make(map[string]*attempt)
	refs := make(map[string]reference)
	var task string
	var hasUser bool
	for _, e := range l.events[1:] {
		switch e.Type {
		case "gate.requested", "gate.decided", "gate.started", "gate.finished", "gate.stale", "planning.trace":
			// Decisions are engine state, never model messages or inherited authority.
			continue
		case editIntent, undoIntent, undoCompleted:
			// Private snapshots are never projected into conversation or evidence.
			continue
		case reviewInputs, reviewFindings:
			if !l.Header.PinnedReview || task != "" || e.TaskID != "" {
				return nil, nil, invalidLog
			}
			continue
		case handoffSaved:
			if task != "" || e.TaskID != "" {
				return nil, nil, invalidLog
			}
			continue
		case handoffImported:
			msg, err := importedHandoffMessage(e)
			if err != nil {
				return nil, nil, err
			}
			state.rounds = append(state.rounds, &round{message: msg})
			continue
		}
		if e.Type == "task.started" {
			if e.TaskID != e.ID || e.Parent != "" {
				return nil, nil, invalidLog
			}
			// A new task also closes the previous invocation's unfinished task.
			task, hasUser = e.TaskID, false
			clear(refs)
			clear(nestedStarts)
			continue
		}
		switch e.Type {
		case compactionStarted:
			if (e.TaskID != "" && e.TaskID != task) || !state.record(l, e) {
				return nil, nil, invalidLog
			}
			continue
		case compactionCheckpoint:
			// Invalid complete snapshots never activate or invalidate an
			// earlier checkpoint. Log.load rejects an unterminated tail.
			if e.TaskID == "" || e.TaskID == task {
				state.record(l, e)
			}
			continue
		case "context.exhausted":
			if e.TaskID == "" && e.Parent == state.boundary {
				continue
			}
		}
		if task == "" || e.TaskID != task {
			return nil, nil, invalidLog
		}
		parent := refs[e.Parent]
		switch e.Type {
		case "task.finished":
			if e.Parent != task {
				return nil, nil, invalidLog
			}
			task = ""
		case "user.message":
			var msg agent.Message
			if e.Parent != task || hasUser || json.Unmarshal(e.Data, &msg) != nil || msg.Role != "user" || msg.Text == "" {
				return nil, nil, invalidLog
			}
			hasUser = true
			state.boundary = e.ID
			state.attempts = nil
			state.rounds = append(state.rounds, &round{id: e.ID, message: msg})
		case "compaction.usage":
			if !l.Header.DelegationEnabled {
				return nil, nil, invalidLog
			}
		case "model.requested":
			if (!l.Header.DelegationEnabled && l.Header.Delegated == nil) || e.Parent != task || !hasUser {
				return nil, nil, invalidLog
			}
		case "delegation.admitted":
			if !l.Header.DelegationEnabled || parent.attempt == nil || parent.attempt.start != e.Parent || parent.attempt.call.Name != "delegate" {
				return nil, nil, invalidLog
			}
		case "model.response":
			var response agent.ModelResponse
			if e.Parent != task || !hasUser || json.Unmarshal(e.Data, &response) != nil || response.Message.Role != "assistant" {
				return nil, nil, invalidLog
			}
			r := &round{id: e.ID, stop: response.StopReason, message: response.Message, calls: make(map[string]*attempt)}
			for _, item := range r.message.Items {
				if call := item.Call; call != nil {
					if call.ID == "" || call.Name == "" {
						return nil, nil, invalidLog
					}
					state.counts[call.ID]++
					if _, duplicate := r.calls[call.ID]; duplicate {
						// The live turn rejects duplicate IDs before dispatch.
						r.calls[call.ID] = nil
					} else {
						r.calls[call.ID] = &attempt{call: *call}
					}
				}
			}
			state.rounds = append(state.rounds, r)
			refs[e.ID] = reference{round: r}
		case "context.exhausted":
			if e.Parent != task || !hasUser {
				return nil, nil, invalidLog
			}
		case "mcp.connection.started":
			// Connecting to compare inventories is authorized separately from invoking a tool.
			var connection struct {
				CallID string `json:"call_id"`
			}
			if parent.round == nil || json.Unmarshal(e.Data, &connection) != nil {
				return nil, nil, invalidLog
			}
			if a := parent.round.calls[connection.CallID]; a == nil || a.call.Name != "mcp_call" {
				return nil, nil, invalidLog
			}
		case "edit.authorized", "approval.requested", "approval.decided", "tool.started", "tool.completed":
			// No event from another task can resolve a previous start.
			if parent.round == nil && parent.attempt == nil || !recordAttempt(e, parent, refs) {
				return nil, nil, invalidLog
			}
			if e.Type == "tool.started" {
				starts = append(starts, refs[e.ID].attempt)
			}
		case "code.tool.started":
			a := &attempt{start: e.ID}
			if json.Unmarshal(e.Data, &a.call) != nil {
				return nil, nil, invalidLog
			}
			nestedStarts[e.ID] = a
			starts = append(starts, a)
		case "code.tool.completed":
			if a := nestedStarts[e.Parent]; a != nil {
				var msg agent.Message
				if json.Unmarshal(e.Data, &msg) != nil || msg.CallID != a.call.ID || msg.Result == nil || a.result != nil {
					return nil, nil, invalidLog
				}
				a.result = msg.Result
			}
		case "code.saved", "code.run", "code.call", "code.finished", "code.approval.requested", "code.approval.decided":
			// Private trace events are never projected into the conversation.
		default:
			return nil, nil, invalidLog
		}
		// References only cover the active task, including all its model rounds.
		if task == "" {
			clear(refs)
		}
	}

	var unknown []Unknown
	for _, a := range starts {
		if a.result == nil {
			outcome := Unknown{ID: a.start, Name: a.call.Name}
			if a.call.Name == "edit_file" {
				var args struct{ Path string }
				if json.Unmarshal([]byte(a.call.Arguments), &args) == nil {
					outcome.Path = args.Path
				}
			}
			unknown = append(unknown, outcome)
		}
	}
	return state.messages(nil), unknown, nil
}

func (s *compactionState) messages(next *CompactionCheckpoint) []agent.Message {
	checkpoint := s.latest()
	additional := make(map[string]bool)
	if next != nil {
		checkpoint = next
		for _, id := range next.Covered {
			additional[id] = true
		}
	}
	var messages []agent.Message
	var inserted bool
	for _, r := range s.rounds {
		if s.covered[r.id] || additional[r.id] {
			if !inserted {
				messages = append(messages, checkpoint.message())
				inserted = true
			}
			continue
		}
		if r.message.Role == "user" {
			messages = append(messages, r.message)
			continue
		}
		// Tool calls, outputs and opaque reasoning form one continuation
		// group. If any pair is missing or ambiguous, none can be replayed.
		intact := r.intact(s.counts)
		var results []agent.Message
		var notes []agent.Item
		msg := r.message
		msg.Items = nil
		for _, item := range r.message.Items {
			if item.Call == nil {
				// An incomplete response group isn't a provider continuation.
				if intact || len(item.Continuation) == 0 {
					msg.Items = append(msg.Items, item)
				}
				continue
			}
			a := r.calls[item.Call.ID]
			if intact {
				msg.Items = append(msg.Items, item)
				results = append(results, agent.Message{Role: "tool", CallID: a.call.ID, Result: a.result})
				continue
			}
			note := "not started; no result recorded"
			switch {
			case a != nil && a.result != nil:
				data, _ := json.Marshal(a.result)
				note = string(data)
			case a != nil && a.start != "":
				note = "unknown tool outcome: started without a recorded result; inspect the workspace before authorizing fresh work"
			}
			notes = append(notes, agent.Item{Text: fmt.Sprintf("[Historical tool %q (call %q): %s]", item.Call.Name, item.Call.ID, note)})
		}
		msg.Items = append(notes, msg.Items...)
		messages = append(append(messages, msg), results...)
	}
	return messages
}

func (r *round) intact(counts map[string]int) bool {
	for _, a := range r.calls {
		if a == nil || a.result == nil || counts[a.call.ID] != 1 {
			return false
		}
	}
	return true
}

func recordAttempt(e Record, parent reference, refs map[string]reference) bool {
	a := parent.attempt
	callOf := func(id string) *attempt {
		if parent.round != nil {
			return parent.round.calls[id]
		}
		if a.call.ID == id {
			return a
		}
		return nil
	}
	available := func() bool { return a != nil && a.result == nil && a.start == "" }
	switch e.Type {
	case "edit.authorized":
		var data agent.EditAuthorizationReceipt
		if parent.round == nil || json.Unmarshal(e.Data, &data) != nil || data.Mode != agent.SessionAutoWrite || data.Call.Name != "edit_file" {
			return false
		}
		a = callOf(data.Call.ID)
		if !available() || a.request != "" || a.authorization != "" || a.call != data.Call {
			return false
		}
		a.authorization = e.ID
	case "approval.requested":
		var data struct{ Call agent.Call }
		if json.Unmarshal(e.Data, &data) != nil || parent.round == nil {
			return false
		}
		a = callOf(data.Call.ID)
		if !available() || a.request != "" || a.authorization != "" || a.call != data.Call {
			return false
		}
		a.request = e.ID
	case "approval.decided":
		var data struct{ Decision agent.Decision }
		if !available() || e.Parent != a.request || a.decision != "" || json.Unmarshal(e.Data, &data) != nil {
			return false
		}
		switch data.Decision {
		case agent.Approved, agent.Denied, agent.Unavailable, agent.Cancelled:
		default:
			return false
		}
		a.decision, a.approved = e.ID, data.Decision == agent.Approved
	case "tool.started":
		var call agent.Call
		if json.Unmarshal(e.Data, &call) != nil {
			return false
		}
		a = callOf(call.ID)
		if !available() || a.call != call || !((parent.round != nil && a.request == "" && a.authorization == "") || (e.Parent == a.decision && a.approved) || (a.authorization != "" && e.Parent == a.authorization)) {
			return false
		}
		a.start = e.ID
	case "tool.completed":
		var msg agent.Message
		if json.Unmarshal(e.Data, &msg) != nil || msg.Role != "tool" || msg.Result == nil {
			return false
		}
		a = callOf(msg.CallID)
		if a == nil || a.result != nil {
			return false
		}
		switch {
		case a.start != "":
			if e.Parent != a.start {
				return false
			}
		case a.authorization != "":
			if e.Parent != a.authorization {
				return false
			}
		case a.request != "":
			if e.Parent != a.decision {
				return false
			}
		default:
			if parent.round == nil {
				return false
			}
		}
		a.result, a.completed = msg.Result, e.ID
	}
	refs[e.ID] = reference{attempt: a}
	return true
}
