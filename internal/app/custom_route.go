package app

import (
	"errors"
	"net/http"
	"strings"

	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/usecase/agent"
)

func resolveCustomRoute(cfg Config, workspace string) (resolvedRoute, bool, error) {
	if cfg.Endpoint != "" {
		if cfg.Provider != "" || !cfg.ExplicitModel {
			return resolvedRoute{}, true, errors.New("select a custom endpoint and its model together with --endpoint and --model")
		}
		config, err := provider.LoadCustomConfig(workspace)
		if err != nil {
			return resolvedRoute{}, true, err
		}
		route, err := config.ResolveEndpointRoute(cfg.Endpoint, cfg.Model)
		if err != nil {
			return resolvedRoute{}, true, err
		}
		return bindCustomRoute(route, workspace, cfg.Transport), true, nil
	}
	config, err := provider.LoadCustomConfig(workspace)
	if err != nil {
		// An unreadable or untrusted file is not the same as malformed
		// ambient data. Never ignore errors for an identifiable selection.
		if errors.Is(err, provider.ErrInvalidCustomConfig) && config.Model.DefaultRoute == "" &&
			!cfg.ExplicitModel && strings.TrimSpace(cfg.OpenAIKey) != "" {
			return resolvedRoute{}, false, nil
		}
		return resolvedRoute{}, true, err
	}
	selection, found, err := config.ResolveRoute(cfg.Model, cfg.ExplicitModel)
	if err != nil || !found {
		return resolvedRoute{}, found, err
	}
	if selection.PlanModel != "" {
		cfg.Model, cfg.ExplicitModel = selection.PlanModel, true
		route, err := resolveChatGPT(cfg, workspace)
		return route, true, err
	}
	return bindCustomRoute(selection.Route, workspace, cfg.Transport), true, nil
}

func resolvePinnedCustomRoute(cfg Config, workspace string) (resolvedRoute, error) {
	config, err := provider.LoadCustomConfig(workspace)
	if err != nil {
		return resolvedRoute{}, err
	}
	saved := cfg.saved
	route, err := config.ResolvePinnedRoute(saved.Account, saved.Endpoint, saved.Model)
	if err != nil {
		return resolvedRoute{}, err
	}
	return bindCustomRoute(route, workspace, cfg.Transport), nil
}

func bindCustomRoute(route provider.CustomRoute, workspace string, transport http.RoundTripper) resolvedRoute {
	return resolvedRoute{
		provider: provider.CustomKind, endpoint: route.EndpointIdentity(), account: route.Account, model: route.Model,
		secrets:  []string{route.Secret()},
		newModel: func(string) agent.Provider { return route.ChatModel(workspace, transport) },
	}
}

// CustomModelRoute is the concrete route from the session header, not an alias.
func (s *Session) CustomModelRoute() (endpoint, account, model string, ok bool) {
	h := s.log.Header
	if h.Provider != provider.CustomKind {
		return "", "", "", false
	}
	return h.Endpoint, h.Account, h.Model, true
}
