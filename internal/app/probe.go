package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/usecase/agent"
)

// ProbeCustomTools sends one synthetic request to a named endpoint and model.
func ProbeCustomTools(ctx context.Context, endpoint, model string, transport http.RoundTripper) error {
	target, err := provider.CustomProbeModel(endpoint, model, transport)
	if err != nil {
		return err
	}
	return probeTools(ctx, target, "custom model")
}

// ProbeChatGPTTools sends one synthetic request on the selected plan route.
func ProbeChatGPTTools(ctx context.Context, model string, transport http.RoundTripper) error {
	route, err := resolveRoute(Config{Provider: "chatgpt", Model: model, ExplicitModel: true, Transport: transport}, "")
	if err != nil {
		return err
	}
	pinned := provider.NewPinnedChatGPTModel(model, "", route.account, transport, func(current ...string) ([]string, error) {
		if textsafe.ContainsSecret(model, current...) {
			return nil, errors.New("invalid ChatGPT model ID")
		}
		return append(route.secrets, current...), nil
	})
	return probeTools(ctx, pinned, "ChatGPT model")
}

// There is no workspace history, session, or broker; the call is not executed.
func probeTools(ctx context.Context, target agent.Provider, label string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	response, err := target.Stream(ctx, agent.ModelRequest{
		Instructions: "For this capability check, call the probe tool exactly once with an empty object.",
		History:      []agent.Message{{Role: "user", Text: "Call the probe tool now."}},
		Tools: []agent.Tool{{Name: "probe", Description: "Demonstrate tool calling without performing an action", Schema: map[string]any{
			"type": "object", "properties": map[string]any{}, "additionalProperties": false,
		}}},
	}, func(string) error { return nil })
	if err != nil {
		return err
	}
	var calls []*agent.Call
	for _, item := range response.Message.Items {
		if item.Call != nil {
			calls = append(calls, item.Call)
		}
	}
	var args map[string]json.RawMessage
	if len(calls) != 1 || calls[0].Name != "probe" || json.Unmarshal([]byte(calls[0].Arguments), &args) != nil || args == nil || len(args) != 0 {
		return errors.New(label + " did not complete the probe tool call; choose a compatible model")
	}
	return nil
}
