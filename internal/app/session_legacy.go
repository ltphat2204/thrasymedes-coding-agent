package app

import (
	"context"
	"os"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// Session retains concrete handles ONLY for the unmigrated capabilities in
// tickets 04–11. Lifecycle, route selection and Turn use the embedded inward
// session and its consumer-owned ports. Remove this bridge as those move.
type Session struct {
	*core.Session
	log   *session.Log
	tools *broker.Workspace
}

func (s *Session) attach(opened *core.Session) {
	s.Session = opened
	// This explicit transitional coupling is not an alternative execution path.
	// Existing later-ticket methods still require the concrete adapter handles.
	if opened.Log != nil {
		s.log = opened.Log.(*sessionruntime.Journal).Log
	}
	if opened.Tools != nil {
		s.tools = opened.Tools.(*sessionruntime.Workspace).Workspace
	}
}
func (s *Session) legacyExtensions() core.Extensions {
	return core.Extensions{
		LoadGuidance: func(opened *core.Session, workspace string, cfg Config) error {
			s.attach(opened)
			return s.loadGuidance(workspace, cfg)
		},
		Compact: func(ctx context.Context, opened *core.Session, model agent.Provider, request agent.ModelRequest, emit agent.Emit, parent string) ([]agent.Message, int, error) {
			s.attach(opened)
			result, err := s.compact(ctx, model, request, session.CompactionOptions{Budget: s.Budget, Emit: emit, Parent: parent, Redact: s.redact})
			return result.History, result.Attempts, err
		},
		Delegate: func(opened *core.Session, model agent.Provider, task string) agent.Broker {
			s.attach(opened)
			return &delegateBroker{Broker: s.tools, parent: s, model: model, task: task}
		},
	}
}
func (s *Session) redact(text string) string                            { return s.Redact(text) }
func (s *Session) provider(ctx context.Context) (agent.Provider, error) { return s.Provider(ctx) }
func validObjectID(id string) bool                                      { return sessionruntime.ValidObjectID(id) }
func canonicalWorkspace(path string) (string, error)                    { return sessionruntime.CanonicalWorkspace(path) }
func headerMode(h session.Header) string {
	if h.WorkspaceMode == "" {
		return session.WorkspaceDirect
	}
	return h.WorkspaceMode
}
func checkWorkspace(h session.Header, path string, info os.FileInfo) error {
	return sessionruntime.VerifyWorkspace(h, path, info)
}
func identityNumbers(info os.FileInfo) (uint64, uint64, error) {
	return sessionruntime.IdentityNumbers(info)
}
