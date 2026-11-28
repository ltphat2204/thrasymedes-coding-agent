package session

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

type Unknown = values.Unknown

// EvidenceView maps persisted envelopes; the inward projection owns policy.
// The caller retains the journal lock throughout projection and append.
func (l *Log) EvidenceView() *core.EvidenceView {
	records := make([]core.Record, len(l.events))
	for i, e := range l.events {
		records[i] = core.Record{ID: e.ID, SessionID: e.SessionID, TaskID: e.TaskID, Type: e.Type, Parent: e.Parent, Sequence: e.Sequence, Timestamp: e.Timestamp, Data: append([]byte(nil), e.Data...)}
	}
	view := core.NewEvidenceView(l.Header, records, l.eventID(l.seq+1), l.seq+1, func(task, kind, parent string, data any) (core.Record, error) {
		e, err := l.Record(task, kind, parent, data)
		return core.Record{ID: e.ID, SessionID: e.SessionID, TaskID: e.TaskID, Type: e.Type, Parent: e.Parent, Sequence: e.Sequence, Timestamp: e.Timestamp, Data: append([]byte(nil), e.Data...)}, err
	}, l.CodeTrace)
	view.ValidateWorkspaceHistory = func() error { _, err := l.Checkpoints(); return err }
	return view
}
func (l *Log) History() ([]agent.Message, []Unknown, error) {
	messages, unknown, err := l.EvidenceView().History()
	if err != nil {
		return nil, nil, err
	}
	checkpoints, err := l.Checkpoints()
	if err != nil {
		return nil, nil, err
	}
	for _, cp := range checkpoints {
		if cp.Status == "undo unknown" {
			unknown = append(unknown, Unknown{ID: cp.ID, Name: "undo", Path: cp.Path})
		}
	}
	return messages, unknown, nil
}
