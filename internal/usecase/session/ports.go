package session

import (
	"context"
	"encoding/json"
	"net/http"
	domain "thrasymedes/internal/domain"
	"thrasymedes/internal/domain/modelroute"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/resources"
	"time"
)

// Record is an application receipt. The storage adapter maps its persisted
// envelope explicitly; schema versions and storage validation stay outside.
type Record struct {
	ID, SessionID, TaskID, Type, Parent string
	Sequence                            uint64
	Timestamp                           time.Time
	Data                                json.RawMessage
}

// Journal is the append-only session history consumed by lifecycle and turns.
// Storage layout and recovery projections remain the adapter's responsibility.
type Journal interface {
	SessionID() string
	Metadata() values.Header
	Close() error
	History() ([]agent.Message, []values.Unknown, error)
	ContextHistory() ([]agent.Message, map[string]bool, error)
	NextTaskID() string
	Record(task, kind, parent string, data any) (Record, error)
	ImportHandoff(values.Handoff) error
	Gates() ([]domain.Gate, error)
	RequestGate(task, kind string, action any, expires time.Time) (domain.Gate, error)
	Gate(string) (domain.Gate, error)
	DecideGate(id, kind, fingerprint string, approve bool) error
	StartGate(id, kind, fingerprint string) (func(any) error, error)
	InvalidateGate(id, kind, fingerprint, reason string) error
	LastRecord(string) (Record, bool)
}

// WorkspaceIdentity is the adapter-verified identity of the selected directory.
// OS file metadata and platform-specific interpretation do not cross this port.
type WorkspaceIdentity struct {
	Path          string
	Device, Inode uint64
}

// Workspace reuses the existing Broker contract: direct and nested calls still
// share prepared-action policy. No use case executes an effect outside it.
type Workspace interface {
	agent.Broker
	Close() error
	GitBacked() bool
	Identity() (WorkspaceIdentity, error)
	CheckDigest() string
	DiscoverNPMChecks() ([]values.NPMCheck, []string)
	SetNPMChecks([]values.NPMCheck) error
	RestrictToPinnedReview()
	ConfigureDocs([]string) error
	EnableMCP(string) error
	EnableTaskLSP() error
	SetHooks(agent.Hooks)
	SetAutoWrite(bool)
	SetEditBoundary(func(path, digest string) bool)
	VerifyCodeMode(context.Context, string) error
	ProtectSecrets(...string) error
}

type RouteBinding struct {
	Endpoint, Account, Model, Secret string
	NewModel                         func(string, http.RoundTripper) agent.Provider
}
type RouteSelection struct {
	PlanAccount string
	PlanModel   string
	APIModel    string
	Route       RouteBinding
}
type CustomRoutes interface {
	HasDefaultRoute() bool
	ResolveRoute(string, bool) (RouteSelection, bool, error)
	ResolveEndpointRoute(string, string) (RouteBinding, error)
	ResolvePinnedRoute(string, string, string) (RouteBinding, error)
	CustomSetupEndpoints() []string
	CustomSetupAccount(string) (modelroute.CustomSetupChoice, error)
}
type PlanConnection interface {
	AccountID() string
	RequirePlan() error
	Secrets() []string
}

// Dependencies are narrow I/O ports, supplied explicitly by the executable.
// There is no global registration or implicit production default.
type Dependencies struct {
	Workflow                WorkflowDependencies
	Review                  ReviewDependencies
	Git                     GitDependencies
	InspectWorkspace        func(string) (WorkspaceIdentity, error)
	CanonicalWorkspace      func(string) (string, error)
	CanonicalExactWorkspace func(string) (string, error)
	VerifyWorkspace         func(values.Header, string, WorkspaceIdentity) error
	CreateWorktree          func(context.Context, string) (values.Header, func(), error)
	ListSavedSessions       func(context.Context, int) (SavedSessionPage, error)
	ReadChildren            func(id, workspace, before string, limit int) (ChildInspections, error)
	OpenJournal             func(string, WorkspaceIdentity) (Journal, error)
	CreateJournal           func(values.Header, WorkspaceIdentity) (Journal, error)
	OpenWorkspace           func(string, string, *values.Header, ...string) (Workspace, error)
	AttachJournal           func(Workspace, Journal)
	ReadHandoff             func(string, WorkspaceIdentity) (values.Handoff, values.Header, error)
	LoadContextLimits       func(string) ([]ContextLimit, error)
	Guidance                resources.GuidanceSources
	Memory                  resources.MemoryReader
	CheckTimeout            time.Duration
	LoadCustomRoutes        func(string) (CustomRoutes, error)
	ReadDefaultRoute        func(string) (func(context.Context, modelroute.APIDefault) error, error)
	ReadCustomDefault       func(string, modelroute.CustomDefault, string) (func(context.Context) error, error)
	ReadPlanDefault         func(string) (func(context.Context, modelroute.ChatGPTDefault) error, error)
	InvalidCustomConfig     error
	LoadPlanConnection      func(string) (PlanConnection, error)
	PreparePlanConnection   func(context.Context, string, string, http.RoundTripper) (PlanConnection, error)
	NewOpenAI               func(string, string, http.RoundTripper) agent.Provider
	NewPlanModel            func(string, string, string, http.RoundTripper, func(...string) ([]string, error)) agent.Provider
	ValidPlanAccount        func(string) bool
}

// DelegatedWorkspace binds the already-decided child scope to concrete I/O.
// Lease mode is selected by the use case, not inferred by the adapter.
type DelegatedWorkspace interface {
	BindDelegation(parent Workspace, paths []string, budget *int) error
	LeaseDelegated(context.Context, bool) (func(), error)
}
