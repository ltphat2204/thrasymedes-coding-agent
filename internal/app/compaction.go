package app

import (
	"context"
	"errors"
	"net/http"

	core "thrasymedes/internal/usecase/session"
)

type CompactionResult = core.CompactionResult

type CompactionRequest struct {
	Dependencies                                  core.Dependencies
	Workspace, SessionID, OpenAIKey, ProjectCheck string
	Transport                                     http.RoundTripper
}

// ErrCompactionCanceled means the operation was canceled after opening the pinned session.
var ErrCompactionCanceled = errors.New("compaction cancelled")

// CompactSession opens and compacts an existing session without starting a turn.
func CompactSession(ctx context.Context, req CompactionRequest) (CompactionResult, error) {
	s, err := Open(ctx, Config{Dependencies: req.Dependencies, Workspace: req.Workspace, SessionID: req.SessionID, Resume: true,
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
