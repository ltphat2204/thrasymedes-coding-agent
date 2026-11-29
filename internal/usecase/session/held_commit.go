package session

import (
	"bytes"
	"context"
	"errors"

	values "thrasymedes/internal/domain/session"
)

// ResolveCommit applies a fresh, explicit response to the exact snapshot shown
// to the developer. Like Turn, it must be serialized by the session controller.
// It never reopens/releases the held journal or continues ticket execution.
func (s *Session) ResolveCommit(ctx context.Context, reviewed Gate, approve bool) (Gate, error) {
	return s.ResolveWorkflowCommit(ctx, s.ID(), reviewed, approve)
}

// ResolveWorkflowCommit locks selected work without surrendering the current
// controller. A ticket run and its active implementation are distinct journals:
// acquire them in runner order, then use exactly the CLI's Git validation. The
// run is never mutated, and resolving its commit cannot approve QA or dispatch
// the dependent ticket. Read-only inspection is never sufficient authority.
func (s *Session) ResolveWorkflowCommit(ctx context.Context, id string, reviewed Gate, approve bool) (Gate, error) {
	if err := ctx.Err(); err != nil {
		return Gate{}, err
	}
	if id == "" {
		id = s.ID()
	}
	workspace := s.WorkspacePath()
	info, err := s.deps.InspectWorkspace(workspace)
	if err != nil {
		return Gate{}, err
	}
	log := s.Log
	if id != s.ID() {
		log, err = s.deps.OpenJournal(id, info)
		if err != nil {
			return Gate{}, err
		}
		defer log.Close()
	}
	if err := s.deps.VerifyWorkspace(log.Metadata(), workspace, info); err != nil {
		return Gate{}, err
	}
	source := log
	sourceID := id
	if record, ok := log.LastRecord(ticketStateRecord); ok {
		view, err := workflowSnapshot(values.WorkflowHistory{SessionID: id}, nil, record)
		if err != nil {
			return Gate{}, err
		}
		sourceID = view.CommitSession
		if sourceID != id {
			if sourceID == s.ID() {
				return Gate{}, errors.New("ticket implementation conflicts with current controller")
			}
			source, err = s.deps.OpenJournal(sourceID, info)
			if err != nil {
				return Gate{}, err
			}
			defer source.Close()
			if source.Metadata().TicketWorkflowOwner != id {
				return Gate{}, errors.New("ticket implementation belongs to a different workflow")
			}
		}
	}
	gates, err := source.Gates()
	if err != nil {
		return Gate{}, err
	}
	current := latestCommitGate(gates)
	if reviewed.ID == "" || reviewed.Kind != CommitGate || current.ID != reviewed.ID ||
		reviewed.Status != values.GatePending || current.Status != values.GatePending ||
		current.Fingerprint != reviewed.Fingerprint || !bytes.Equal(current.Action, reviewed.Action) ||
		!current.Expires.Equal(reviewed.Expires) {
		return current, errors.New("commit review is stale, expired, mismatched or belongs to another action")
	}
	operation := "reject"
	if approve {
		operation = "approve"
	}
	return commitProposalHeld(ctx, CommitRequest{Operation: operation, Workspace: workspace,
		SessionID: sourceID, Fingerprint: reviewed.Fingerprint}, s.deps, workspace, info, source)
}
