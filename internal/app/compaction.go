package app

import (
	"context"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/session"
	"thrasymedes/internal/textsafe"
)

func (s *Session) provider(ctx context.Context) (agent.Provider, error) {
	model := s.model
	if s.prepareModel != nil {
		var err error
		model, err = s.prepareModel(ctx, s)
		if err != nil {
			return nil, err
		}
	}
	if model != nil && s.hooks.BeforeModelRequest != nil {
		model = observedModel{Provider: model, hook: s.hooks.BeforeModelRequest}
	}
	return model, nil
}

func (s *Session) redact(text string) string { return textsafe.Redact(text, s.secrets...) }

// Compact updates a pinned session's model context without starting a turn or
// invoking a broker operation. Provider preparation is lazy on the no-op path.
func (s *Session) Compact(ctx context.Context) (session.CompactionResult, error) {
	history, _, err := s.log.History()
	if err != nil {
		return session.CompactionResult{}, err
	}
	request := agent.ModelRequest{Instructions: agent.CodingInstructions + s.guidance, History: history, Tools: s.tools.Tools(), MaxOutputTokens: s.budget.OutputReserve}
	return s.compact(ctx, nil, request, session.CompactionOptions{Manual: true, Budget: s.budget, Redact: s.redact, Prepare: s.provider})
}
