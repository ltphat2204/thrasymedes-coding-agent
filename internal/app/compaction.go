package app

import (
	"context"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
	"thrasymedes/internal/textsafe"
)

func (s *Session) provider(ctx context.Context) (agent.Provider, error) {
	if s.prepareModel != nil {
		return s.prepareModel(ctx, s)
	}
	return s.model, nil
}

func (s *Session) redact(text string) string { return textsafe.Redact(text, s.secrets...) }

// Compact updates a pinned session's model context without starting a turn or
// invoking a broker operation. Provider preparation is lazy on the no-op path.
func (s *Session) Compact(ctx context.Context) (session.CompactionResult, error) {
	history, _, err := s.log.History()
	if err != nil {
		return session.CompactionResult{}, err
	}
	request := agent.ModelRequest{Instructions: agent.CodingInstructions, History: history, Tools: s.tools.Tools(), MaxOutputTokens: s.budget.OutputReserve}
	return s.log.Compact(ctx, nil, request, session.CompactionOptions{Manual: true, Budget: s.budget, Redact: s.redact, Prepare: s.provider})
}
