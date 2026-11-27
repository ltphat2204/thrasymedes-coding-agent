package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// Session retains concrete handles ONLY for the unmigrated capabilities in
// tickets 02–11. Lifecycle, route selection and Turn use the embedded inward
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
		DraftPlan: func(ctx context.Context, opened *core.Session, task, prompt string, d workflow.Decision) (session.Gate, string, error) {
			s.attach(opened)
			gate, err := s.draftPlan(ctx, task, prompt, d, session.Gate{}, "")
			if err != nil || gate.ID != "" {
				return gate, "", err
			}
			var draft PlanDraft
			record, ok := s.log.LastRecord("planning.draft")
			if !ok || record.TaskID != task || json.Unmarshal(record.Data, &draft) != nil {
				return gate, "", errors.New("missing recorded planning findings")
			}
			return gate, planFindings(draft), nil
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
func (s *Session) turn(ctx context.Context, prompt string, approve agent.Approve, present ObserveTurn, aligned *alignmentAction) (TurnEvent, agent.Outcome, error) {
	return s.TurnAligned(ctx, prompt, approve, present, aligned)
}
func validObjectID(id string) bool                   { return sessionruntime.ValidObjectID(id) }
func canonicalWorkspace(path string) (string, error) { return sessionruntime.CanonicalWorkspace(path) }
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
