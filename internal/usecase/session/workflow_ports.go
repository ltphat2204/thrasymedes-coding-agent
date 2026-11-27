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
	ReviewedChanges func(Journal, Workspace) ([]ReviewedChange, error)

	// Explicit Git transitions until ticket 06 migrates publication policy.
	CommitProposal      func(context.Context, WorkflowCommitRequest) (values.Gate, error)
	CheckTicketCheckout func(context.Context, string) error
	VerifyTicketCommit  func(context.Context, string, string, string) error

	// Session construction still attaches the later-ticket delegation extension.
	// This callback does not own workflow policy or concrete lifecycle defaults.
	OpenSession func(context.Context, Config) (*Session, error)
}

var ErrNoWorkflowCommitProposal = errors.New("no commit proposal for that session")

type WorkflowCommitRequest struct {
	Operation, Workspace, SessionID, ReviewID, Message, Fingerprint string
}
