// Package toolbroker owns tool authority, dispatch and direct/nested receipt
// coordination. Adapters prepare concrete actions and perform bounded I/O.
package toolbroker

import (
	"context"
	"encoding/json"
	"slices"
	"thrasymedes/internal/usecase/agent"
)

const (
	readTool           = "read_file"
	editTool           = "edit_file"
	directoryTool      = "list_directory"
	codeTool           = "code"
	checkLogTool       = "read_check_log"
	GitBoundaryRefusal = "tool unavailable: the broker cannot enforce the Git approval boundary for this tool; verify independently outside the managed task"
)

// Scope is shared by advertisement, dispatch and concrete mutation enforcement.
// It holds no I/O handles. Parent authority remains live while the parent waits.
type Scope struct {
	Parent       *Scope
	Paths        map[string]bool
	Budget       *int
	PinnedReview bool
	CodeEnabled  bool
	AutoWrite    bool // Invocation-only; never inherited by Delegate.
}

func (s *Scope) Delegate(parent *Scope, paths []string, budget *int) {
	s.Parent, s.Budget, s.CodeEnabled = parent, budget, parent.CodeEnabled
	s.Paths = make(map[string]bool, len(paths))
	for _, path := range paths {
		s.Paths[path] = true
	}
}
func (s *Scope) Delegated() bool { return s.Parent != nil }
func (s *Scope) AllowsEdit(path string, leased bool) bool {
	return !s.Delegated() || (leased && s.Paths[path])
}
func GitToolDenied(name string, gitBacked bool) bool {
	return gitBacked && slices.Contains([]string{"run_project_check", "mcp_call", "lsp_definition", "lsp_references", "lsp_hover", "lsp_document_symbols", "lsp_workspace_symbols", "lsp_diagnostics"}, name)
}
func (s *Scope) Refusal(name string, nested, gitBacked bool) string {
	if s.Parent != nil {
		if name != readTool && !(name == editTool && len(s.Paths) > 0) && !(name == codeTool && !nested && s.CodeEnabled) {
			return "tool denied by delegated scope"
		}
		if refusal := s.Parent.Refusal(name, nested, gitBacked); refusal != "" {
			return refusal
		}
	}
	if s.PinnedReview && (nested || name != codeTool) {
		return "tool denied: pinned review is read-only and uses only its recorded inputs"
	}
	if nested && name == directoryTool {
		return "tool denied in Code Mode"
	}
	if GitToolDenied(name, gitBacked) {
		return GitBoundaryRefusal
	}
	return ""
}

// ReviewBoundary applies task-level safety policy after concrete review bytes
// have been prepared, before any approval or mutation can begin.
func (s *Scope) ReviewBoundary(path, digest string, boundary func(string, string) bool) (bool, agent.PreparedAction, agent.ToolResult) {
	if boundary == nil || !boundary(path, digest) {
		return false, agent.PreparedAction{}, agent.ToolResult{}
	}
	if s.Delegated() {
		return true, agent.PreparedAction{}, agent.ToolResult{Error: "sensitive edit denied: use the parent's workflow safety gate"}
	}
	return true, agent.PreparedAction{Paused: true}, agent.ToolResult{Error: "edit paused by the workflow safety boundary; no file was changed"}
}
func (s *Scope) takeNestedCall() bool {
	if s.Budget == nil {
		return true
	}
	if *s.Budget <= 0 {
		return false
	}
	*s.Budget--
	return true
}

// Effects prepares filesystem/network actions; Worker only runs the verified
// isolated interpreter. Neither can choose dispatch/approval/receipt policy.
type Effects interface {
	AvailableTools() []agent.Tool
	Prepare(context.Context, agent.Call, bool, string, agent.Emit) (agent.PreparedAction, agent.ToolResult)
	GitBacked() bool
}
type CodeJournal interface {
	SavedScript(string) (string, bool)
	CodeCalls(string) ([]CodeCall, error)
	CompletedCheckLog(string) (agent.ToolResult, error)
}
type CodeCall struct {
	Number        int
	Name, Outcome string
	Approval      agent.Decision
}
type WorkerResult struct {
	Summary   string
	Truncated bool
}
type Worker interface {
	Execute(context.Context, string, string, func(context.Context, string, json.RawMessage) (json.RawMessage, error)) (WorkerResult, error)
}
type IsolationError struct{ Err error }

func (e *IsolationError) Error() string { return e.Err.Error() }
func (e *IsolationError) Unwrap() error { return e.Err }

type RejectedCall struct {
	Name string
	Args json.RawMessage
	Err  error
}

func (e *RejectedCall) Error() string { return e.Err.Error() }
func (e *RejectedCall) Unwrap() error { return e.Err }

type Broker struct {
	Scope   *Scope
	Effects Effects
	Journal CodeJournal
	Worker  Worker
	Secrets []string
	Hooks   agent.Hooks
}

func (b *Broker) Tools() []agent.Tool {
	return slices.DeleteFunc(b.Effects.AvailableTools(), func(t agent.Tool) bool { return b.toolRefusal(t.Name, false) != "" })
}
func (b *Broker) toolRefusal(name string, nested bool) string {
	gitBacked := false
	if GitToolDenied(name, true) {
		gitBacked = b.Effects.GitBacked()
	}
	return b.Scope.Refusal(name, nested, gitBacked)
}
func (b *Broker) Invoke(ctx context.Context, call agent.Call, parent string, approve agent.Approve, emit agent.Emit) (message agent.Message, blocked bool, err error) {
	emit, done := b.observeTool(call, false, emit)
	defer func() { done(ctx, message, err) }()
	if refusal := b.toolRefusal(call.Name, false); refusal != "" {
		return agent.ExecutePreparedAction(ctx, call, parent, approve, emit, agent.PreparedAction{}, agent.ToolResult{Error: refusal})
	}
	if call.Name == codeTool {
		return b.invokeCode(ctx, call, parent, approve, emit)
	}
	action, result := b.Effects.Prepare(ctx, call, false, parent, emit)
	// Only the direct main-agent dispatch may consume this fresh invocation's
	// grant, after all concrete validation and workflow boundaries have passed.
	if b.Scope.AutoWrite && !b.Scope.Delegated() && !b.Scope.PinnedReview && call.Name == editTool && action.Edit != nil && action.Run != nil && !action.Paused && result.Error == "" {
		action.Authorization = agent.SessionAutoWrite
	}
	return agent.ExecutePreparedAction(ctx, call, parent, approve, emit, action, result)
}
