package app

import (
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// Session retains concrete handles only for delegation execution (ticket 12).
// Lifecycle, workflow, Git, review and Turn use inward policy and ports.
// Ticket 12 must remove these concrete assertions with the delegation bridge.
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
		Delegate: func(opened *core.Session, model agent.Provider, task string) agent.Broker {
			s.attach(opened)
			return &delegateBroker{Broker: s.tools, parent: s, model: model, task: task}
		},
	}
}
func (s *Session) redact(text string) string { return s.Redact(text) }
