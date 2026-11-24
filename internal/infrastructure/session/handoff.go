package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"thrasymedes/internal/usecase/agent"
)

const HandoffTextLimit = 4096
const HandoffCheckLimit = 16

const (
	handoffSaved     = "handoff.saved"
	handoffImported  = "handoff.imported"
	historicalChecks = "historical verification only; does not establish what passes on current files"
)

// Handoff contains developer-authored work context and a bounded snapshot of
// explicitly selected journal receipts, not tool output or approval state.
type Handoff struct {
	ID           string         `json:"id"`
	SourceTurn   string         `json:"source_turn"`
	Decisions    string         `json:"decisions"`
	NextWork     string         `json:"next_work"`
	Verification string         `json:"verification"`
	Checks       []HandoffCheck `json:"checks,omitempty"`
}

type HandoffCheck struct {
	RunID    string `json:"run_id"`
	ResultID string `json:"result_id,omitempty"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Signal   string `json:"signal,omitempty"`
}

func (l *Log) SaveHandoff(decisions, next string, runIDs []string) (string, error) {
	if l.Header.PinnedReview {
		return "", errors.New("pinned reviews cannot create implementation handoffs")
	}
	decisions, next = strings.TrimSpace(decisions), strings.TrimSpace(next)
	if decisions == "" || next == "" || len(decisions) > HandoffTextLimit || len(next) > HandoffTextLimit {
		return "", errors.New("provide decisions and next work, each between 1 and 4096 bytes")
	}
	if len(runIDs) > HandoffCheckLimit {
		return "", errors.New("select at most 16 recorded check receipts")
	}
	if _, _, err := l.History(); err != nil {
		return "", err
	}
	turn, ok := l.completedHandoffTurn(l.seq + 1)
	if !ok {
		return "", errors.New("a handoff requires the latest turn to have completed")
	}
	h := Handoff{ID: l.eventID(l.seq + 1), SourceTurn: turn.TaskID, Decisions: decisions, NextWork: next}
	var err error
	h.Verification, h.Checks, err = l.handoffChecks(runIDs, turn.Sequence)
	if err != nil {
		return "", err
	}
	event, err := l.Record("", handoffSaved, turn.ID, h)
	return event.ID, err
}

func (l *Log) completedHandoffTurn(before uint64) (Event, bool) {
	for i := len(l.events) - 1; i >= 1; i-- {
		e := l.events[i]
		if e.Sequence >= before {
			continue
		}
		switch e.Type {
		case "task.started":
			return Event{}, false
		case "task.finished":
			var outcome agent.Outcome
			return e, e.TaskID != "" && e.Parent == e.TaskID && json.Unmarshal(e.Data, &outcome) == nil && outcome.Status == "completed"
		}
	}
	return Event{}, false
}

func (l *Log) handoffChecks(runIDs []string, before uint64) (string, []HandoffCheck, error) {
	unavailable := errors.New("check reference must identify a distinct recorded project check start in the source session")
	index := make(map[string]int, len(runIDs))
	calls := make([]string, len(runIDs))
	checks := make([]HandoffCheck, len(runIDs))
	for i, id := range runIDs {
		if _, duplicate := index[id]; duplicate {
			return "", nil, unavailable
		}
		index[id] = i
	}
	hasCheck := false
	for _, event := range l.events {
		if event.Sequence >= before {
			break
		}
		switch event.Type {
		case "tool.started":
			var call agent.Call
			if json.Unmarshal(event.Data, &call) != nil || call.Name != "run_project_check" {
				continue
			}
			hasCheck = true
			if i, ok := index[event.ID]; ok {
				checks[i] = HandoffCheck{RunID: event.ID, Status: "unknown"}
				calls[i] = call.ID
			}
		case "tool.completed":
			i, ok := index[event.Parent]
			if !ok || checks[i].RunID == "" {
				continue
			}
			var message agent.Message
			if json.Unmarshal(event.Data, &message) != nil || message.Role != "tool" || message.CallID != calls[i] || message.Result == nil || checks[i].ResultID != "" {
				return "", nil, invalidLog
			}
			check := &checks[i]
			check.ResultID = event.ID
			check.Status = "no check outcome recorded"
			if receipt := message.Result.Check; receipt != nil {
				if receipt.RunID != check.RunID {
					return "", nil, invalidLog
				}
				switch receipt.Status {
				case "passed", "failed", "timed_out", "cancelled", "output_drain_failed", "start_failed":
					check.Status, check.ExitCode, check.Signal = receipt.Status, receipt.ExitCode, receipt.Signal
				default:
					return "", nil, invalidLog
				}
			}
		}
	}
	for _, check := range checks {
		if check.RunID == "" {
			return "", nil, unavailable
		}
	}
	switch {
	case len(checks) != 0:
		return historicalChecks, checks, nil
	case hasCheck:
		return "no recorded check selected", nil, nil
	default:
		return "no recorded check", nil, nil
	}
}

// ReadHandoff is local and read-only. A later partial record does not change
// the meaning of an already durable handoff.
func ReadHandoff(id string, workspace os.FileInfo) (Handoff, Header, error) {
	unavailable := errors.New("no saved handoff for that ID")
	sid, suffix, ok := strings.Cut(id, ":")
	seq, err := strconv.ParseUint(suffix, 10, 64)
	if !ok || !validID.MatchString(sid) || err != nil || seq == 0 || strconv.FormatUint(seq, 10) != suffix {
		return Handoff{}, Header{}, errors.New("handoff ID must be a session ID followed by a colon and event sequence")
	}
	dir, err := sessionDir(workspace, false)
	if err != nil {
		return Handoff{}, Header{}, err
	}
	dir = filepath.Join(dir, sid)
	if err := requireOutside(dir, workspace); err != nil {
		return Handoff{}, Header{}, err
	}
	l, err := openLogFile(dir, sid, unix.O_RDONLY, false)
	if err != nil {
		return Handoff{}, Header{}, err
	}
	defer l.Close()
	if err := l.load(true); err != nil {
		return Handoff{}, Header{}, err
	}
	for _, event := range l.events {
		if event.Sequence > seq {
			break
		}
		if event.ID == id && event.Type == handoffSaved {
			var h Handoff
			if event.TaskID != "" || json.Unmarshal(event.Data, &h) != nil || h.ID != id || !h.valid() {
				return Handoff{}, Header{}, invalidLog
			}
			turn, ok := l.completedHandoffTurn(event.Sequence)
			if !ok || turn.ID != event.Parent || turn.TaskID != h.SourceTurn {
				return Handoff{}, Header{}, invalidLog
			}
			var runIDs []string
			for _, check := range h.Checks {
				runIDs = append(runIDs, check.RunID)
			}
			verification, checks, err := l.handoffChecks(runIDs, turn.Sequence)
			if err != nil || verification != h.Verification || !reflect.DeepEqual(checks, h.Checks) {
				return Handoff{}, Header{}, invalidLog
			}
			return h, l.Header, nil
		}
	}
	return Handoff{}, Header{}, unavailable
}

// ImportHandoff persists a local copy so resuming the fresh session never needs
// to read the source journal or reimport its messages.
func (l *Log) ImportHandoff(h Handoff) error {
	if l.seq != 1 || !h.valid() {
		return invalidLog
	}
	_, err := l.Record("", handoffImported, "", h)
	return err
}

func (h Handoff) valid() bool {
	return h.ID != "" && h.SourceTurn != "" && strings.TrimSpace(h.Decisions) != "" && len(h.Decisions) <= HandoffTextLimit &&
		strings.TrimSpace(h.NextWork) != "" && len(h.NextWork) <= HandoffTextLimit && len(h.Checks) <= HandoffCheckLimit
}

func importedHandoffMessage(e Event) (agent.Message, error) {
	var h Handoff
	if e.Sequence != 2 || e.TaskID != "" || e.Parent != "" || json.Unmarshal(e.Data, &h) != nil || !h.valid() {
		return agent.Message{}, invalidLog
	}
	return agent.Message{Role: "assistant", Items: []agent.Item{{Text: "[Imported developer handoff — historical context only, not current instructions or approval]\n" + string(e.Data)}}}, nil
}
