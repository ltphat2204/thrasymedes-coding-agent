package session

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	session "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
)

// Inspect and decide are local journal operations. No provider is resolved.
func WorkspaceGate(workspace, id, kind, fingerprint, decision string, deps Dependencies) (session.Gate, error) {
	if deps.CanonicalWorkspace == nil {
		return session.Gate{}, errors.New("session dependencies are required")
	}
	workspace, err := deps.CanonicalWorkspace(workspace)
	if err != nil {
		return session.Gate{}, err
	}
	sessionID, _, ok := strings.Cut(id, ":")
	if !ok || sessionID == "" {
		return session.Gate{}, errors.New("provide a gate ID")
	}
	info, err := deps.InspectWorkspace(workspace)
	if err != nil {
		return session.Gate{}, err
	}
	log, err := deps.OpenJournal(sessionID, info)
	if err != nil {
		return session.Gate{}, err
	}
	defer log.Close()
	if err := deps.VerifyWorkspace(log.Metadata(), workspace, info); err != nil {
		return session.Gate{}, err
	}
	if decision != "" {
		if kind == "github-pr" && decision == "approve" {
			return session.Gate{}, errors.New("PR creation is manual; use thras pr prepare")
		}
		if decision != "approve" && decision != "reject" {
			return session.Gate{}, errors.New("invalid gate decision")
		}
		if kind == PlanAlignmentGate && decision == "approve" {
			g, err := log.Gate(id)
			var draft PlanDraft
			if err != nil || json.Unmarshal(g.Action, &draft) != nil || draft.Clarification != "" {
				return session.Gate{}, errors.New("cannot approve a draft requiring clarification; reject and revise with an answer")
			}
		}
		if err := log.DecideGate(id, kind, fingerprint, decision == "approve"); err != nil {
			return session.Gate{}, err
		}
	}
	return log.Gate(id)
}

func (s *Session) ResumeAlignment(ctx context.Context, gate session.Gate, approve agent.Approve,
	present ObserveTurn) (TurnEvent, agent.Outcome, error) {
	info, err := s.deps.InspectWorkspace(s.WorkspacePath())
	if err != nil {
		return TurnEvent{}, agent.Outcome{}, err
	}
	if err := s.deps.VerifyWorkspace(s.Log.Metadata(), s.WorkspacePath(), info); err != nil {
		return TurnEvent{}, agent.Outcome{}, err
	}
	var action AlignmentAction
	var draft PlanDraft
	if gate.Kind == PlanAlignmentGate {
		draft, err = s.approvedPlan(ctx, gate)
		if err != nil {
			return TurnEvent{}, agent.Outcome{}, err
		}
		if len(draft.Manifest.Tickets) != 0 {
			return TurnEvent{}, agent.Outcome{}, errors.New("resume this plan through the ticket runner")
		}
		encoded, _ := json.Marshal(draft.Phases)
		action = AlignmentAction{Prompt: draft.Prompt + "\n\nApproved planning context (data):\n" + string(encoded), Decision: draft.Decision}
	} else if (gate.Kind != AlignmentGate && gate.Kind != escalationGate) || json.Unmarshal(gate.Action, &action) != nil || action.Prompt == "" {
		return TurnEvent{}, agent.Outcome{}, errors.New("invalid alignment action")
	}
	// Use the action stored in the locked journal, not a caller-supplied copy.
	stored, err := s.Log.Gate(gate.ID)
	if err != nil || stored.Fingerprint != gate.Fingerprint || string(stored.Action) != string(gate.Action) {
		return TurnEvent{}, agent.Outcome{}, errors.New("alignment action changed")
	}
	if err := ctx.Err(); err != nil {
		return TurnEvent{}, agent.Outcome{}, err
	}
	finish, err := s.Log.StartGate(gate.ID, gate.Kind, gate.Fingerprint)
	if err != nil {
		return TurnEvent{}, agent.Outcome{}, err
	}
	if gate.Kind == PlanAlignmentGate && !planImplements(draft.Decision) {
		out := agent.Outcome{Status: "completed", Text: planFindings(draft)}
		return TurnEvent{TaskID: gate.TaskID}, out, finish(struct{ Status string }{out.Status})
	}
	event, outcome, err := s.TurnAligned(ctx, action.Prompt, approve, present, &action)
	var waiting *AlignmentWait
	if err != nil && !errors.As(err, &waiting) {
		return event, outcome, err
	}
	if finishErr := finish(struct {
		TaskID string `json:"task_id"`
		Status string `json:"status"`
	}{event.TaskID, outcome.Status}); finishErr != nil {
		return event, outcome, finishErr
	}
	return event, outcome, err
}
