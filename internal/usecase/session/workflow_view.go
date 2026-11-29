package session

import (
	"encoding/json"
	"errors"

	values "thrasymedes/internal/domain/session"
)

// WorkflowSnapshot is a local read projection, not a workflow runner. Consumers
// serialize it with Turn and other operations on the held Session.
type WorkflowSnapshot struct {
	History          values.WorkflowHistory
	Tickets          []WorkflowTicketStatus
	TicketsTruncated bool
	Commit           Gate
	CommitSession    string
	Alignment        Gate
	Gates            []WorkflowGateStatus
	LinkedRun        string
}

type WorkflowTicketStatus struct{ ID, Status, Implementation, Review string }
type WorkflowGateStatus struct{ ID, Kind, Status string }

// WorkflowInspection contains only the routing/state/gate receipts needed by a
// local workflow view. It confers no append ownership or mutation authority.
type WorkflowInspection struct {
	Header  values.Header
	History values.WorkflowHistory
	State   Record
	Gates   []Gate
}

func (s *Session) InspectWorkflow() (WorkflowSnapshot, error) { return s.InspectWorkflowID("") }

// InspectWorkflowID reads the selected work in this workspace. An explicit run
// ID lets a conversation inspect a ticket runner without opening it as a normal
// conversation or dispatching ResumeTicketWorkflow. The current session uses
// its held journal; other sessions use a validated read-only prefix adapter.
func (s *Session) InspectWorkflowID(id string) (WorkflowSnapshot, error) {
	if id == "" {
		id = s.ID()
	}
	workspace := s.WorkspacePath()
	info, err := s.deps.InspectWorkspace(workspace)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	selected, err := s.workflowInspection(id, info)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	view, err := workflowSnapshot(selected.History, selected.Gates, selected.State)
	if err != nil {
		return view, err
	}
	if view.CommitSession != id {
		child, err := s.workflowInspection(view.CommitSession, info)
		if err != nil {
			return view, err
		}
		if child.Header.TicketWorkflowOwner != id {
			return view, errors.New("ticket implementation belongs to a different workflow")
		}
		view.Commit = latestCommitGate(child.Gates)
	}
	return view, nil
}

func (s *Session) workflowInspection(id string, info WorkspaceIdentity) (WorkflowInspection, error) {
	if id == s.ID() {
		snapshot, err := inspectionView(s.Log)
		if err != nil {
			return WorkflowInspection{}, err
		}
		if err := s.deps.VerifyWorkspace(snapshot.Header, s.WorkspacePath(), info); err != nil {
			return WorkflowInspection{}, err
		}
		history, err := snapshot.WorkflowHistory(id, "")
		if err != nil {
			return WorkflowInspection{}, err
		}
		state, _ := s.Log.LastRecord(ticketStateRecord)
		gates, err := s.Log.Gates()
		return WorkflowInspection{Header: snapshot.Header, History: history, State: state, Gates: gates}, err
	}
	if s.deps.Workflow.InspectSnapshot == nil {
		return WorkflowInspection{}, errors.New("workflow inspection unavailable")
	}
	selected, err := s.deps.Workflow.InspectSnapshot(id, info)
	if err == nil {
		err = s.deps.VerifyWorkspace(selected.Header, s.WorkspacePath(), info)
	}
	return selected, err
}

func workflowSnapshot(history values.WorkflowHistory, gates []Gate, record Record) (WorkflowSnapshot, error) {
	view := WorkflowSnapshot{History: history, CommitSession: history.SessionID, Commit: latestCommitGate(gates)}
	for _, gate := range gates {
		if gate.Kind == AlignmentGate || gate.Kind == escalationGate || gate.Kind == PlanAlignmentGate {
			view.Alignment = gate
		}
		if gate.Status != values.GateFinished {
			view.Gates = append(view.Gates, WorkflowGateStatus{gate.ID, gate.Kind, string(gate.Status)})
			if len(view.Gates) > 20 {
				view.Gates = view.Gates[1:]
			}
		}
	}
	if record.Type == "" {
		// A not-yet-consumed planning gate has planned tickets but no runner state.
		if view.Alignment.Kind == PlanAlignmentGate {
			var draft PlanDraft
			if json.Unmarshal(view.Alignment.Action, &draft) != nil {
				return view, ErrInvalidPlanningDraft
			}
			for _, ticket := range draft.Manifest.Tickets {
				if len(view.Tickets) == 100 {
					view.TicketsTruncated = true
					break
				}
				view.Tickets = append(view.Tickets, WorkflowTicketStatus{ID: ticket.ID, Status: "planned (not execution evidence)"})
			}
			if view.Alignment.Status == values.GateFinished {
				var receipt planWorkflowReceipt
				if json.Unmarshal(view.Alignment.Outcome, &receipt) == nil {
					view.LinkedRun = receipt.Workflow
				}
			}
		}
		return view, nil
	}
	var state ticketWorkflowState
	if json.Unmarshal(record.Data, &state) != nil {
		return view, errors.New("invalid ticket workflow state")
	}
	if state.Draft != nil {
		decision := state.Draft.Decision
		view.History.Decision = &decision
	}
	if state.Active != nil && state.Active.Implementation != "" {
		view.CommitSession = state.Active.Implementation
	}
	tickets := state.Plan.Tickets
	if len(tickets) > 100 {
		tickets = tickets[:100]
		view.TicketsTruncated = true
	}
	accepted := map[string]ticketAccepted{}
	for _, done := range state.Accepted {
		accepted[done.ID] = done
	}
	for _, ticket := range tickets {
		item := WorkflowTicketStatus{ID: ticket.ID, Status: "waiting"}
		if done, ok := accepted[ticket.ID]; ok {
			item.Status, item.Implementation, item.Review = "accepted", done.Implementation, done.Review
		} else if state.Active != nil && state.Active.ID == ticket.ID {
			item.Status, item.Implementation = "active", state.Active.Implementation
		}
		view.Tickets = append(view.Tickets, item)
	}
	return view, nil
}
