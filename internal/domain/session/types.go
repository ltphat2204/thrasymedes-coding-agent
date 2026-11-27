// Package session contains session values shared by use cases and storage adapters.
package session

import (
	domain "thrasymedes/internal/domain"
	"thrasymedes/internal/domain/workflow"
)

type Gate = domain.Gate
type GateStatus = domain.GateStatus

const (
	GatePending  = domain.GatePending
	GateApproved = domain.GateApproved
	GateRejected = domain.GateRejected
	GateExpired  = domain.GateExpired
	GateUnknown  = domain.GateUnknown
	GateStale    = domain.GateStale
	GateFinished = domain.GateFinished
)

const (
	WorkspaceDirect   = "direct"
	WorkspaceWorktree = "worktree"
)

type Header struct {
	DelegationEnabled      bool             `json:"delegation_enabled,omitempty"`
	Delegated              *DelegationScope `json:"delegated,omitempty"`
	AdaptiveTicketWorkflow bool             `json:"adaptive_ticket_workflow,omitempty"`
	TicketWorkflowOwner    string           `json:"ticket_workflow_owner,omitempty"`
	TicketWorkflow         bool             `json:"ticket_workflow,omitempty"`
	PinnedReview           bool             `json:"pinned_review,omitempty"`
	Workspace              string           `json:"workspace"`
	WorkspaceMode          string           `json:"workspace_mode,omitempty"`
	GitBacked              bool             `json:"git_backed,omitempty"`
	ManagedWorktree        *ManagedWorktree `json:"managed_worktree,omitempty"`
	Device                 uint64           `json:"device"`
	Inode                  uint64           `json:"inode"`
	Provider               string           `json:"provider"`
	Endpoint               string           `json:"endpoint,omitempty"`
	Account                string           `json:"account,omitempty"`
	Model                  string           `json:"model"`
	CheckDigest            string           `json:"project_check_digest,omitempty"`
	NPMChecks              []NPMCheck       `json:"npm_checks,omitempty"`
	CredentialFingerprint  string           `json:"credential_fingerprint,omitempty"`
}

type DelegationScope struct {
	Parent     string   `json:"parent_session_id"`
	ParentTask string   `json:"parent_task_id"`
	Mode       string   `json:"mode"`
	Assignment string   `json:"assignment"`
	Paths      []string `json:"paths,omitempty"`
}

type ManagedWorktree struct {
	GitDir string       `json:"git_dir"`
	Admin  FileIdentity `json:"admin"`
	Common FileIdentity `json:"common"`
	Link   FileIdentity `json:"link"`
	Token  string       `json:"token"`
}
type FileIdentity struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}
type NPMCheck struct {
	Name       string   `json:"name"`
	Argv       []string `json:"argv"`
	Definition string   `json:"definition"`
}
type Unknown struct{ ID, Name, Path string }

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

type PreferenceEvaluation struct {
	Context   PreferenceContext    `json:"context"`
	Decisions []PreferenceDecision `json:"decisions"`
}
type PreferenceContext struct {
	Language string `json:"language,omitempty"`
	Task     string `json:"task,omitempty"`
	Path     string `json:"path,omitempty"`
}
type PreferenceScope struct {
	Repos     []string `json:"repos,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Paths     []string `json:"paths,omitempty"`
}
type PreferenceDecision struct {
	ID            string          `json:"id"`
	Layer         string          `json:"layer"`
	Source        string          `json:"source"`
	Scope         PreferenceScope `json:"scope"`
	AppliesTo     []string        `json:"applies_to,omitempty"`
	Decision      string          `json:"decision"`
	Reason        string          `json:"reason"`
	WorkflowPhase workflow.Phase  `json:"workflow_phase,omitempty"`
}
type PreferencePin struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}
type TaskPreferences struct {
	Pins       []PreferencePin       `json:"preference_pins,omitempty"`
	Evaluation *PreferenceEvaluation `json:"preference_evaluation,omitempty"`
}
