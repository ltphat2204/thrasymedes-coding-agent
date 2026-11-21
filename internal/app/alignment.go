package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
	"thrasymedes/internal/workflow"
)

const AlignmentGate = "alignment"
const escalationGate = "sensitive_edit"

type alignmentAction struct {
	Prompt     string            `json:"prompt"`
	Decision   workflow.Decision `json:"workflow_decision"`
	RiskDigest string            `json:"sensitive_edit_fingerprint,omitempty"`
}

type AlignmentWait struct{ Gate session.Gate }

func (a *AlignmentWait) Error() string { return string(a.Gate.Status) }

func (s *Session) Alignment() (session.Gate, error) {
	gates, err := s.log.Gates()
	if err != nil {
		return session.Gate{}, err
	}
	for i := len(gates) - 1; i >= 0; i-- {
		if gates[i].Kind == AlignmentGate || gates[i].Kind == escalationGate || gates[i].Kind == PlanAlignmentGate {
			return gates[i], nil
		}
	}
	return session.Gate{}, nil
}

// Inspect and decide are local journal operations. No provider is resolved.
func WorkspaceGate(workspace, id, kind, fingerprint, decision string) (session.Gate, error) {
	workspace, err := canonicalWorkspace(workspace)
	if err != nil {
		return session.Gate{}, err
	}
	sessionID, _, ok := strings.Cut(id, ":")
	if !ok || sessionID == "" {
		return session.Gate{}, errors.New("provide a gate ID")
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return session.Gate{}, err
	}
	log, err := session.Open(sessionID, info)
	if err != nil {
		return session.Gate{}, err
	}
	defer log.Close()
	if err := checkWorkspace(log.Header, workspace, info); err != nil {
		return session.Gate{}, err
	}
	if decision != "" {
		if kind == PullRequestGate && decision == "approve" {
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
	present func(session.Event, any) error) (session.Event, agent.Outcome, error) {
	info, err := os.Stat(s.WorkspacePath())
	if err != nil {
		return session.Event{}, agent.Outcome{}, err
	}
	if err := checkWorkspace(s.log.Header, s.WorkspacePath(), info); err != nil {
		return session.Event{}, agent.Outcome{}, err
	}
	var action alignmentAction
	var draft PlanDraft
	if gate.Kind == PlanAlignmentGate {
		draft, err = s.approvedPlan(ctx, gate)
		if err != nil {
			return session.Event{}, agent.Outcome{}, err
		}
		if len(draft.Manifest.Tickets) != 0 {
			return session.Event{}, agent.Outcome{}, errors.New("resume this plan through the ticket runner")
		}
		encoded, _ := json.Marshal(draft.Phases)
		action = alignmentAction{Prompt: draft.Prompt + "\n\nApproved planning context (data):\n" + string(encoded), Decision: draft.Decision}
	} else if (gate.Kind != AlignmentGate && gate.Kind != escalationGate) || json.Unmarshal(gate.Action, &action) != nil || action.Prompt == "" {
		return session.Event{}, agent.Outcome{}, errors.New("invalid alignment action")
	}
	// Use the action stored in the locked journal, not a caller-supplied copy.
	stored, err := s.log.Gate(gate.ID)
	if err != nil || stored.Fingerprint != gate.Fingerprint || string(stored.Action) != string(gate.Action) {
		return session.Event{}, agent.Outcome{}, errors.New("alignment action changed")
	}
	if err := ctx.Err(); err != nil {
		return session.Event{}, agent.Outcome{}, err
	}
	finish, err := s.log.StartGate(gate.ID, gate.Kind, gate.Fingerprint)
	if err != nil {
		return session.Event{}, agent.Outcome{}, err
	}
	if gate.Kind == PlanAlignmentGate && !planImplements(draft.Decision) {
		out := agent.Outcome{Status: "completed", Text: planFindings(draft)}
		return session.Event{TaskID: gate.TaskID}, out, finish(struct{ Status string }{out.Status})
	}
	event, outcome, err := s.turn(ctx, action.Prompt, approve, present, &action)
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
