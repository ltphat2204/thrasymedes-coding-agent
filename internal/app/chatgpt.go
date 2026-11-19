package app

import (
	"errors"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/provider"
	"thrasymedes/internal/textsafe"
)

func resolveChatGPT(cfg Config, workspace string) (resolvedRoute, error) {
	if cfg.saved == nil && (!cfg.ExplicitModel || !validModel.MatchString(cfg.Model)) {
		return resolvedRoute{}, errors.New("select a ChatGPT model with --model; see thras models list --provider chatgpt")
	}
	if cfg.saved != nil && (cfg.saved.Endpoint != provider.ChatGPTEndpoint || cfg.saved.Account == "") {
		return resolvedRoute{}, errModelRoute
	}
	conn, err := provider.LoadChatGPTConnection(workspace)
	if err != nil {
		return resolvedRoute{}, err
	}
	if cfg.saved != nil && cfg.saved.Account != conn.AccountID() {
		return resolvedRoute{}, errors.New("session belongs to a different ChatGPT account; reconnect the original account or start a new session")
	}
	token, err := conn.InferenceCredential()
	if err != nil {
		return resolvedRoute{}, err
	}
	secrets := conn.Secrets()
	if textsafe.ContainsSecret(cfg.Model, secrets...) {
		return resolvedRoute{}, errors.New("invalid ChatGPT model ID")
	}
	return resolvedRoute{
		provider: "chatgpt", endpoint: provider.ChatGPTEndpoint, account: conn.AccountID(), secrets: secrets,
		newModel: func(model string) agent.Provider {
			return provider.NewChatGPTResponses(model, token, cfg.Transport, secrets...)
		},
	}, nil
}
