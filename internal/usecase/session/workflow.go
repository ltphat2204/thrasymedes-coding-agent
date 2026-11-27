package session

import (
	"encoding/json"
	"errors"

	session "thrasymedes/internal/domain/session"
)

type ResumeAction uint8

const (
	ResumeConversation ResumeAction = iota
	ResumeAlignedTurn
	ResumeWaiting
	ResumePlannedWorkflow
)

type ResumeRouting struct {
	Action ResumeAction
	Gate   Gate
}

var ErrInvalidPlanningDraft = errors.New("invalid planning draft")

// ResumeRoute inspects the durable alignment decision without dispatching work.
// A caller can render it, resume an approved turn, or continue its ticket run.
func (s *Session) ResumeRoute() (ResumeRouting, error) {
	gate, err := s.Alignment()
	if err != nil {
		return ResumeRouting{}, err
	}
	route := ResumeRouting{Gate: gate}
	if gate.Kind == PlanAlignmentGate && (gate.Status == session.GateApproved || gate.Status == session.GateFinished) {
		var draft PlanDraft
		if json.Unmarshal(gate.Action, &draft) != nil {
			return ResumeRouting{}, ErrInvalidPlanningDraft
		}
		if len(draft.Manifest.Tickets) != 0 {
			route.Action = ResumePlannedWorkflow
			return route, nil
		}
	}
	switch gate.Status {
	case session.GateApproved:
		route.Action = ResumeAlignedTurn
	case session.GatePending, session.GateRejected, session.GateExpired, session.GateUnknown, session.GateStale:
		route.Action = ResumeWaiting
	}
	return route, nil
}

// ExplainWorkflow loads only durable local routing data from the original workspace.
func ExplainWorkflow(workspace, id, taskID string, deps Dependencies) (session.WorkflowHistory, error) {
	workspace, err := deps.CanonicalWorkspace(workspace)
	if err != nil {
		return session.WorkflowHistory{}, err
	}
	identity, err := deps.InspectWorkspace(workspace)
	if err != nil {
		return session.WorkflowHistory{}, errors.New("could not identify the workspace directory")
	}
	header, report, err := deps.Workflow.InspectWorkflow(id, taskID, identity)
	if err != nil {
		return session.WorkflowHistory{}, err
	}
	if err := deps.VerifyWorkspace(header, workspace, identity); err != nil {
		return session.WorkflowHistory{}, err
	}
	return report, nil
}
