package app

import (
	"context"

	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

type observedModel struct {
	agent.Provider
	hook func(agent.ModelObservation)
}

func (m observedModel) Stream(ctx context.Context, request agent.ModelRequest, delta func(string) error) (*agent.ModelResponse, error) {
	agent.Observe(m.hook, agent.ModelObservation{ToolCount: len(request.Tools)})
	return m.Provider.Stream(ctx, request, delta)
}

func (s *Session) compact(ctx context.Context, model agent.Provider, request agent.ModelRequest, options session.CompactionOptions) (result session.CompactionResult, err error) {
	event := agent.CompactionObservation{Manual: options.Manual}
	agent.Observe(s.hooks.BeforeCompaction, event)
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
		agent.Observe(s.hooks.AfterCompaction, event)
	}()
	return s.log.Compact(ctx, model, request, options)
}
