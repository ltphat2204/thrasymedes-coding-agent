package session

import (
	"errors"
	"net/http"
	"strings"

	"thrasymedes/internal/usecase/agent"
)

func resolveCustomRoute(cfg Config, workspace string) (resolvedRoute, bool, error) {
	if cfg.Endpoint != "" {
		if cfg.Provider != "" || !cfg.ExplicitModel {
			return resolvedRoute{}, true, errors.New("select a custom endpoint and its model together with --endpoint and --model")
		}
		config, err := cfg.Dependencies.LoadCustomRoutes(workspace)
		if err != nil {
			return resolvedRoute{}, true, err
		}
		route, err := config.ResolveEndpointRoute(cfg.Endpoint, cfg.Model)
		if err != nil {
			return resolvedRoute{}, true, err
		}
		if pin := cfg.customSetupPin; pin != nil && (route.Endpoint != pin.Endpoint || route.Account != pin.Account || route.Model != pin.Model) {
			return resolvedRoute{}, true, errors.New("custom endpoint or account changed; reselect the route")
		}
		return bindCustomRoute(route, workspace, cfg.Transport), true, nil
	}
	config, err := cfg.Dependencies.LoadCustomRoutes(workspace)
	if err != nil {
		// An unreadable or untrusted file is not the same as malformed
		// ambient data. Never ignore errors for an identifiable selection.
		if !cfg.requireStartupRoute && errors.Is(err, cfg.Dependencies.InvalidCustomConfig) && !config.HasDefaultRoute() &&
			!cfg.ExplicitModel && strings.TrimSpace(cfg.OpenAIKey) != "" {
			return resolvedRoute{}, false, nil
		}
		return resolvedRoute{}, true, err
	}
	if cfg.requireStartupRoute && !cfg.ExplicitModel && !config.HasDefaultRoute() {
		return resolvedRoute{}, true, errNoStartupDefault
	}
	selection, found, err := config.ResolveRoute(cfg.Model, cfg.ExplicitModel)
	if err != nil || !found {
		return resolvedRoute{}, found, err
	}
	if selection.APIModel != "" {
		cfg.Model, cfg.Provider, cfg.pinDirectAPI = selection.APIModel, "openai", true
		route, err := resolveRoute(cfg, workspace)
		route.model = selection.APIModel
		return route, true, err
	}
	if selection.PlanModel != "" {
		cfg.Model, cfg.ExplicitModel, cfg.startupPlanAccount = selection.PlanModel, true, selection.PlanAccount
		route, err := resolveChatGPT(cfg, workspace)
		return route, true, err
	}
	return bindCustomRoute(selection.Route, workspace, cfg.Transport), true, nil
}

func resolvePinnedCustomRoute(cfg Config, workspace string) (resolvedRoute, error) {
	config, err := cfg.Dependencies.LoadCustomRoutes(workspace)
	if err != nil {
		return resolvedRoute{}, err
	}
	saved := cfg.Saved
	route, err := config.ResolvePinnedRoute(saved.Account, saved.Endpoint, saved.Model)
	if err != nil {
		return resolvedRoute{}, err
	}
	return bindCustomRoute(route, workspace, cfg.Transport), nil
}

func bindCustomRoute(route RouteBinding, workspace string, transport http.RoundTripper) resolvedRoute {
	return resolvedRoute{
		provider: CustomKind, endpoint: route.Endpoint, account: route.Account, model: route.Model,
		secrets:  []string{route.Secret},
		newModel: func(string) agent.Provider { return route.NewModel(workspace, transport) },
	}
}

// CustomModelRoute is the concrete route from the session header, not an alias.
func (s *Session) CustomModelRoute() (endpoint, account, model string, ok bool) {
	h := s.Log.Metadata()
	if h.Provider != CustomKind {
		return "", "", "", false
	}
	return h.Endpoint, h.Account, h.Model, true
}
