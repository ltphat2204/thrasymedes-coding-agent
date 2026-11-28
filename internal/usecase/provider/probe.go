package provider

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// ProbeCustomTools sends one synthetic request to a named endpoint and model.
func (m Management) ProbeCustomTools(ctx context.Context, endpoint, model string) error {
	config, err := m.LoadCustomConfig("")
	if err != nil {
		return err
	}
	route, err := config.ResolveEndpointRoute(endpoint, model)
	if err != nil {
		return err
	}
	return probeTools(ctx, m.NewCustomModel(route), "custom model")
}

// ProbeChatGPTTools reuses the session route rules and refresh protection.
func (m Management) ProbeChatGPTTools(ctx context.Context, model string) error {
	config := m.Session
	config.Provider = "chatgpt"
	config.Model = model
	config.ExplicitModel = true
	pinned, err := core.PlanProbeModel(config)
	if err != nil {
		return err
	}
	return probeTools(ctx, pinned, "ChatGPT model")
}

// There is no workspace, journal or broker: the returned call is never executed.
func probeTools(ctx context.Context, target agent.Provider, label string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	response, err := target.Stream(ctx, agent.ModelRequest{
		Instructions: "For this capability check, call the probe tool exactly once with an empty object.",
		History:      []agent.Message{{Role: "user", Text: "Call the probe tool now."}},
		Tools:        []agent.Tool{{Name: "probe", Description: "Demonstrate tool calling without performing an action", Schema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}},
	}, func(string) error { return nil })
	if err != nil {
		return err
	}
	var calls []*agent.Call
	if response != nil {
		for _, item := range response.Message.Items {
			if item.Call != nil {
				calls = append(calls, item.Call)
			}
		}
	}
	var args map[string]json.RawMessage
	if len(calls) != 1 || calls[0].Name != "probe" || json.Unmarshal([]byte(calls[0].Arguments), &args) != nil || args == nil || len(args) != 0 {
		return errors.New(label + " did not complete the probe tool call; choose a compatible model")
	}
	return nil
}
