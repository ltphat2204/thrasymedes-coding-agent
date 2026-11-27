package app

import (
	"context"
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
