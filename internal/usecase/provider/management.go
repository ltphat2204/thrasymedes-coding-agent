// Package provider implements presentation-independent provider management.
package provider

import (
	"context"
	"errors"

	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

const ChatGPTUsageURL = "https://chatgpt.com/settings/usage"

type Browser func(context.Context, string) error
type ChatGPTLoginOptions struct {
	NewRegistration bool
	AccountID       string
}
type ChatGPTLogout struct{ HadConnection, RevocationConfirmed bool }

var ErrChatGPTAccountChanged = errors.New("active ChatGPT account changed; review logout again")

// ListedModel is catalog data, not proof of protocol or tool support.
type ListedModel struct{ ID, DisplayName string }

// Accounts owns the I/O lifecycle of credentials and OAuth registrations.
// Tokens are deliberately absent from management requests and results.
type Accounts interface {
	Login(context.Context, ChatGPTLoginOptions) (string, error)
	// Logout checks a nonempty expected account under the same lock as effects.
	// Empty preserves the CLI's unconfirmed active-account operation.
	Logout(context.Context, string) (ChatGPTLogout, error)
	Registrations() ([]string, string, error)
	Select(string) error
	ValidID(string) bool
}
type Catalog interface {
	ChatGPT(context.Context) ([]ListedModel, error)
	ChatGPTAccount(context.Context, string) ([]ListedModel, error)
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
	return m.Accounts.Logout(ctx, "")
}

// LogoutChatGPTAccount binds explicit confirmation to one exact identity. The
// account adapter must compare under its credential mutation lock before any
// remote revocation or local disconnection, not in a separate read operation.
func (m Management) LogoutChatGPTAccount(ctx context.Context, account string) (ChatGPTLogout, error) {
	if account == "" || !m.Accounts.ValidID(account) {
		return ChatGPTLogout{}, ErrChatGPTAccountChanged
	}
	return m.Accounts.Logout(ctx, account)
}
func (m Management) ListChatGPTRegistrations() ([]string, string, error) {
	return m.Accounts.Registrations()
}
func (m Management) SelectChatGPTRegistration(id string) error { return m.Accounts.Select(id) }

// DiscoverChatGPT binds discovery to the reviewed registration. The adapter
// checks it again under the credential lock before renewal or dispatch.
func (m Management) DiscoverChatGPT(ctx context.Context, account string) ([]ListedModel, error) {
	if m.Accounts == nil || m.Catalog == nil || account == "" {
		return nil, ErrChatGPTAccountChanged
	}
	_, active, err := m.Accounts.Registrations()
	if err != nil || active != account {
		return nil, ErrChatGPTAccountChanged
	}
	models, err := m.Catalog.ChatGPTAccount(ctx, account)
	if err != nil {
		return nil, err
	}
	_, active, err = m.Accounts.Registrations()
	if err != nil || active != account {
		return nil, ErrChatGPTAccountChanged
	}
	return models, nil
}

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
