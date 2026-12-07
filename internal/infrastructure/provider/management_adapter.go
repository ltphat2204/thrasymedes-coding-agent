package provider

import (
	"context"
	"errors"
	"net/http"

	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/usecase/agent"
	management "thrasymedes/internal/usecase/provider"
	core "thrasymedes/internal/usecase/session"
)

// Management constructs only concrete I/O bindings. The executable chooses this
// adapter bundle and injects the already selected session route dependencies.
func Management(transport http.RoundTripper, browser management.Browser, dependencies core.Dependencies) management.Management {
	adapter := managementAdapter{transport: transport, browser: Browser(browser)}
	return management.Management{
		Accounts: adapter, Catalog: adapter,
		LoadCustomConfig: func(workspace string) (*modelroute.Config, error) {
			config, err := LoadCustomConfig(workspace)
			if err != nil {
				return nil, err
			}
			return config.SelectionConfig(), nil
		},
		NewCustomModel: func(route modelroute.Route) agent.Provider { return AdaptCustomRoute(route).ChatModel("", transport) },
		Session:        core.Config{Dependencies: dependencies, Transport: transport},
	}
}

type managementAdapter struct {
	transport http.RoundTripper
	browser   Browser
}

func (a managementAdapter) Login(ctx context.Context, options management.ChatGPTLoginOptions) (string, error) {
	return LoginChatGPT(ctx, a.transport, a.browser, ChatGPTLoginOptions(options))
}
func (a managementAdapter) Logout(ctx context.Context, expected string) (management.ChatGPTLogout, error) {
	result, err := LogoutChatGPTAccount(ctx, a.transport, expected)
	if errors.Is(err, errChatGPTAccountChanged) {
		err = management.ErrChatGPTAccountChanged
	}
	return management.ChatGPTLogout(result), err
}
func (a managementAdapter) Registrations() ([]string, string, error) {
	return ListChatGPTRegistrations()
}
func (a managementAdapter) Select(id string) error { return SelectChatGPTRegistration(id) }
func (a managementAdapter) ValidID(id string) bool { return ValidChatGPTAccountID(id) }
func (a managementAdapter) ChatGPT(ctx context.Context) ([]management.ListedModel, error) {
	models, err := ListChatGPTModels(ctx, a.transport)
	return mapModels(models, err)
}
func (a managementAdapter) ChatGPTAccount(ctx context.Context, account string) ([]management.ListedModel, error) {
	models, err := listChatGPTAccountModels(ctx, a.transport, account)
	if errors.Is(err, errChatGPTAccountChanged) {
		err = management.ErrChatGPTAccountChanged
	}
	return mapModels(models, err)
}
func (a managementAdapter) Custom(ctx context.Context, route modelroute.Route) ([]management.ListedModel, error) {
	models, err := ListCustomModels(ctx, route, a.transport)
	return mapModels(models, err)
}
func mapModels(models []ListedModel, err error) ([]management.ListedModel, error) {
	if models == nil || err != nil {
		return nil, err
	}
	out := make([]management.ListedModel, len(models))
	for i, model := range models {
		out[i] = management.ListedModel(model)
	}
	return out, nil
}
