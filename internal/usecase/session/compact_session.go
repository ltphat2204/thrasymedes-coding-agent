package session

import (
	"context"
	"thrasymedes/internal/usecase/agent"
)

// Compact updates the pinned model context, without creating a new turn or
// broker action. Provider preparation is lazy, including the no-op path.
func (s *Session) Compact(ctx context.Context) (CompactionResult, error) {
	history, _, err := s.Log.History()
	if err != nil {
		return CompactionResult{}, err
	}
	request := agent.ModelRequest{Instructions: agent.CodingInstructions + s.Guidance, History: history, Tools: s.Tools.Tools(), MaxOutputTokens: s.Budget.OutputReserve}
	return s.compact(ctx, nil, request, CompactionOptions{Manual: true, Budget: s.Budget, Redact: s.Redact, Prepare: s.Provider})
}

func (s *Session) compact(ctx context.Context, model agent.Provider, request agent.ModelRequest, options CompactionOptions) (result CompactionResult, err error) {
	event := agent.CompactionObservation{Manual: options.Manual}
	agent.Observe(s.Hooks.BeforeCompaction, event)
	defer func() {
		event.Status = "unchanged"
		switch {
		case ctx.Err() != nil:
			event.Status = "cancelled"
		case err != nil:
			event.Status = "failed"
		case result.CheckpointID != "":
			event.Status = "completed"
		}
		agent.Observe(s.Hooks.AfterCompaction, event)
	}()
	view, err := evidenceView(s.Log)
	if err != nil {
		return result, err
	}
	return view.Compact(ctx, model, request, options)
}
