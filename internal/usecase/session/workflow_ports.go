package session

import (
	"context"
	"errors"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
)

type Gate = values.Gate

// PlanningReader permits only brokered reads and records the exact artifact
// digests used by a draft. No filesystem or broker implementation leaks inward.
type PlanningReader interface {
	agent.Broker
	Pin(string) agent.ToolResult
	Inputs() map[string]string
}

type PlanningWorkspace interface {
	Workspace
	PlanningReader() PlanningReader
	PlanningRevision(context.Context) (string, error)
	CheckPlanningInputs(map[string]string) error
	ReviewArtifacts
}

func (s *Session) planningWorkspace() PlanningWorkspace { return s.Tools.(PlanningWorkspace) }

// ReviewedChange is a journal-attributed edit compared to its live postimage.
// Private checkpoint bytes and filesystem metadata stay in the adapter.
type ReviewedChange struct {
	Problem     string
	MatchesLive bool
}

// WorkflowDependencies contains the I/O used by alignment, planning and ticket
// orchestration. Readiness, QA/correction, freshness and gate order are NOT ports:
// they are owned by the workflow use cases.
type WorkflowDependencies struct {
	ExactWorkspace  func(string) (string, error)
	ReadManifest    func(workspace, path string) ([]byte, error)
	InspectWorkflow func(id, task string, identity WorkspaceIdentity) (values.Header, values.WorkflowHistory, error)
	// InspectState returns only the last validated ticket.workflow.state receipt,
	// not arbitrary journal access. Use cases own its private state schema.
	InspectState func(id string, identity WorkspaceIdentity) (values.Header, Record, error)
	// InspectSnapshot is a frozen read-only prefix, capped at 4 MiB per journal.
	// A workflow view opens at most the selected run and its active implementation.
	InspectSnapshot func(id string, identity WorkspaceIdentity) (WorkflowInspection, error)
	ReviewedChanges func(Journal, Workspace) ([]ReviewedChange, error)

	// Session construction still attaches the later-ticket delegation extension.
	// This callback does not own workflow policy or concrete lifecycle defaults.
}

var ErrNoWorkflowCommitProposal = errors.New("no commit proposal for that session")

type WorkflowCommitRequest struct {
	Operation, Workspace, SessionID, ReviewID, Message, Fingerprint string
}
