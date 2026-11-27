// Package provider implements presentation-independent provider management.
package provider

import (
	"context"

	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/modelroute"
	core "thrasymedes/internal/usecase/session"
)

const ChatGPTUsageURL = "https://chatgpt.com/settings/usage"

type Browser func(context.Context, string) error
type ChatGPTLoginOptions struct {
	NewRegistration bool
	AccountID       string
}
type ChatGPTLogout struct{ HadConnection, RevocationConfirmed bool }

// ListedModel is catalog data, not proof of protocol or tool support.
type ListedModel struct{ ID, DisplayName string }

// Accounts owns the I/O lifecycle of credentials and OAuth registrations.
// Tokens are deliberately absent from management requests and results.
type Accounts interface {
	Login(context.Context, ChatGPTLoginOptions) (string, error)
	Logout(context.Context) (ChatGPTLogout, error)
	Registrations() ([]string, string, error)
	Select(string) error
	ValidID(string) bool
}
type Catalog interface {
	ChatGPT(context.Context) ([]ListedModel, error)
	Custom(context.Context, modelroute.Route) ([]ListedModel, error)
}

// Management consumes explicit adapters, with no concrete defaults. Selection
// and the synthetic probe stay here; HTTP, OAuth and trusted storage stay out.
type Management struct {
	Accounts         Accounts
	Catalog          Catalog
	LoadCustomConfig func(string) (*modelroute.Config, error)
	NewCustomModel   func(modelroute.Route) agent.Provider
	Session          core.Config
}

func (m Management) ValidChatGPTAccountID(id string) bool { return m.Accounts.ValidID(id) }
func (m Management) LoginChatGPT(ctx context.Context, options ChatGPTLoginOptions) (string, error) {
	return m.Accounts.Login(ctx, options)
}
func (m Management) LogoutChatGPT(ctx context.Context) (ChatGPTLogout, error) {
	return m.Accounts.Logout(ctx)
}
func (m Management) ListChatGPTRegistrations() ([]string, string, error) {
	return m.Accounts.Registrations()
}
func (m Management) SelectChatGPTRegistration(id string) error { return m.Accounts.Select(id) }

// ListModels fetches a fresh catalog without selecting an inference route.
func (m Management) ListModels(ctx context.Context, endpoint string) ([]ListedModel, error) {
	if endpoint == "" {
		return m.Catalog.ChatGPT(ctx)
	}
	config, err := m.LoadCustomConfig("")
	if err != nil {
		return nil, err
	}
	route, err := config.CatalogRoute(endpoint)
	if err != nil {
		return nil, err
	}
	return m.Catalog.Custom(ctx, route)
}
