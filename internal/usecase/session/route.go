package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/usecase/agent"
)

// resolvedRoute keeps adapter construction and route identity together at the
// application seam. Session setup and the broker do not select a fallback.
type resolvedRoute struct {
	provider, endpoint, account string
	model                       string // concrete model when selected by alias
	secrets                     []string
	credentialFingerprint       string
	newModel                    func(model string) agent.Provider
	prepareModel                func(context.Context, *Session) (agent.Provider, error)
}

func resolveRoute(cfg Config, workspace string) (resolvedRoute, error) {
	if !cfg.Resume && cfg.Provider == "" {
		if route, found, err := resolveCustomRoute(cfg, workspace); found || err != nil {
			return route, err
		}
	}
	switch cfg.Provider {
	case "", "openai":
		key := strings.TrimSpace(cfg.OpenAIKey)
		if key == "" && (!cfg.requireStartupRoute || validModel.MatchString(cfg.Model)) {
			return resolvedRoute{}, errOpenAIKeyRequired
		}
		if !validModel.MatchString(cfg.Model) || strings.Contains(cfg.Model, key) {
			return resolvedRoute{}, errors.New("invalid OpenAI model ID; specify a supported Responses model with --model")
		}
		var endpoint, account string
		// Existing implicit and explicit invocations retain their historical
		// fingerprint-only format; saved API defaults pin the complete binding.
		if cfg.pinDirectAPI || (cfg.Resume && cfg.Saved != nil && (cfg.Saved.Endpoint != "" || cfg.Saved.Account != "")) {
			endpoint, account = modelroute.APIEndpoint, modelroute.APIAccount
		}
		return resolvedRoute{
			provider: "openai", endpoint: endpoint, account: account, secrets: []string{key},
			credentialFingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte("thras/openai/credential/v1\x00"+key))),
			newModel:              func(model string) agent.Provider { return cfg.Dependencies.NewOpenAI(model, key, cfg.Transport) },
		}, nil
	case "chatgpt":
		return resolveChatGPT(cfg, workspace)
	case CustomKind:
		if cfg.Saved != nil {
			return resolvePinnedCustomRoute(cfg, workspace)
		}
	}
	return resolvedRoute{}, errors.New("unknown provider; choose openai or chatgpt")
}
