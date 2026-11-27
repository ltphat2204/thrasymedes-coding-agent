package session

import (
	"errors"
	values "thrasymedes/internal/domain/session"
)

var invalidLog = errors.New("invalid or unsupported session history; refusing to resume")

const (
	editIntent     = "workspace.edit.intent"
	undoIntent     = "workspace.undo.intent"
	undoCompleted  = "workspace.undo.completed"
	reviewInputs   = "review.inputs"
	reviewFindings = "review.findings"
)

// EvidenceView is an immutable, adapter-validated journal snapshot plus a
// locked append capability. It owns replay, compaction and handoff policy; it
// never opens files, resolves credentials, or executes a workspace operation.
// The owner must retain its existing journal lock until the operation returns.
type EvidenceView struct {
	Header       values.Header
	events       []Record
	NextID       string
	NextSequence uint64
	Record       func(task, kind, parent string, data any) (Record, error)
	CodeTrace    func(string) (CodeTrace, error)
	// ValidateWorkspaceHistory checks private persisted snapshots without exposing
	// their before/after bytes to application or inspection results.
	ValidateWorkspaceHistory func() error
}

func NewEvidenceView(header values.Header, records []Record, nextID string, nextSequence uint64,
	appendRecord func(string, string, string, any) (Record, error), trace func(string) (CodeTrace, error)) *EvidenceView {
	return &EvidenceView{Header: header, events: records, NextID: nextID, NextSequence: nextSequence, Record: appendRecord, CodeTrace: trace}
}

// EvidenceJournal exposes only the snapshot needed by compaction and handoff.
// It is separate from the lifecycle Journal contract, not a universal repository.
type EvidenceJournal interface{ EvidenceView() *EvidenceView }

func evidenceView(j Journal) (*EvidenceView, error) {
	source, ok := j.(EvidenceJournal)
	if !ok {
		return nil, errors.New("session evidence capability is required")
	}
	return source.EvidenceView(), nil
}

func (s *Session) SaveHandoff(decisions, next string, checks []string) (string, error) {
	view, err := evidenceView(s.Log)
	if err != nil {
		return "", err
	}
	return view.SaveHandoff(s.Redact(decisions), s.Redact(next), checks)
}
