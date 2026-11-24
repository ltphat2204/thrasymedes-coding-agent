package app

import (
	"context"
	"errors"
	"net/http"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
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

type CompactionResult = session.CompactionResult

type CompactionRequest struct {
	Workspace, SessionID, OpenAIKey, ProjectCheck string
	Transport                                     http.RoundTripper
}

// ErrCompactionCanceled means the operation was canceled after opening the pinned session.
var ErrCompactionCanceled = errors.New("compaction cancelled")

// CompactSession opens and compacts an existing session without starting a turn.
func CompactSession(ctx context.Context, req CompactionRequest) (CompactionResult, error) {
	s, err := Open(ctx, Config{Workspace: req.Workspace, SessionID: req.SessionID, Resume: true,
		OpenAIKey: req.OpenAIKey, ProjectCheck: req.ProjectCheck, Transport: req.Transport})
	if err != nil {
		return CompactionResult{}, err
	}
	defer s.Close()
	result, err := s.Compact(ctx)
	if ctx.Err() == context.Canceled {
		return result, ErrCompactionCanceled
	}
	return result, err
}

// Compact updates a pinned session's model context without starting a turn or
// invoking a broker operation. Provider preparation is lazy on the no-op path.
func (s *Session) Compact(ctx context.Context) (CompactionResult, error) {
	history, _, err := s.log.History()
	if err != nil {
		return CompactionResult{}, err
	}
	request := agent.ModelRequest{Instructions: agent.CodingInstructions + s.guidance, History: history, Tools: s.tools.Tools(), MaxOutputTokens: s.budget.OutputReserve}
	return s.compact(ctx, nil, request, session.CompactionOptions{Manual: true, Budget: s.budget, Redact: s.redact, Prepare: s.provider})
}
