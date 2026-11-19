package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/provider"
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
	poolAlias                   string
	pool                        []provider.CustomRoute
}

func resolveRoute(cfg Config, workspace string) (resolvedRoute, error) {
	if !cfg.Resume && cfg.Provider == "" {
		if route, found, err := resolveCustomRoute(cfg); found || err != nil {
			return route, err
		}
	}
	switch cfg.Provider {
	case "", "openai":
		key := strings.TrimSpace(cfg.OpenAIKey)
		if key == "" {
			return resolvedRoute{}, errors.New("set OPENAI_API_KEY to use the OpenAI Responses provider")
		}
		if !validModel.MatchString(cfg.Model) || strings.Contains(cfg.Model, key) {
			return resolvedRoute{}, errors.New("invalid OpenAI model ID; specify a supported Responses model with --model")
		}
		return resolvedRoute{
			provider: "openai", secrets: []string{key},
			credentialFingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte("thras/openai/credential/v1\x00"+key))),
			newModel:              func(model string) agent.Provider { return provider.NewOpenAI(model, key, cfg.Transport) },
		}, nil
	case "chatgpt":
		return resolveChatGPT(cfg, workspace)
	case provider.CustomKind:
		if cfg.saved != nil {
			return resolvePinnedCustomRoute(cfg)
		}
	}
	return resolvedRoute{}, errors.New("unknown provider; choose openai or chatgpt")
}
