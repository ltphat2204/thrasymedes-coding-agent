package app

import (
	"context"
	"net/http"

	"thrasymedes/internal/infrastructure/provider"
)

const ChatGPTUsageURL = provider.ChatGPTUsageURL

// Browser opens a sign-in URL using the caller's presentation environment.
type Browser func(context.Context, string) error

type ChatGPTLoginOptions struct {
	NewRegistration bool
	AccountID       string
}

type ChatGPTLogout struct {
	HadConnection, RevocationConfirmed bool
}

// ListedModel is catalog data, not proof of protocol or tool support.
type ListedModel struct {
	ID, DisplayName string
}

func ValidChatGPTAccountID(id string) bool { return provider.ValidChatGPTAccountID(id) }

func LoginChatGPT(ctx context.Context, transport http.RoundTripper, browser Browser, options ChatGPTLoginOptions) (string, error) {
	return provider.LoginChatGPT(ctx, transport, provider.Browser(browser), provider.ChatGPTLoginOptions(options))
}

func LogoutChatGPT(ctx context.Context, transport http.RoundTripper) (ChatGPTLogout, error) {
	result, err := provider.LogoutChatGPT(ctx, transport)
	return ChatGPTLogout(result), err
}

func ListChatGPTRegistrations() ([]string, string, error) {
	return provider.ListChatGPTRegistrations()
}

func SelectChatGPTRegistration(account string) error {
	return provider.SelectChatGPTRegistration(account)
}

// ListModels fetches a fresh catalog, without selecting an inference route.
func ListModels(ctx context.Context, endpoint string, transport http.RoundTripper) ([]ListedModel, error) {
	var models []provider.ListedModel
	var err error
	if endpoint != "" {
		models, err = provider.ListCustomModels(ctx, endpoint, transport)
	} else {
		models, err = provider.ListChatGPTModels(ctx, transport)
	}
	if models == nil || err != nil {
		return nil, err
	}
	out := make([]ListedModel, len(models))
	for i, model := range models {
		out[i] = ListedModel(model)
	}
	return out, nil
}
