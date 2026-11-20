package app

import (
	"context"
	"net/http"

	"thrasymedes/internal/provider"
)

const ChatGPTUsageURL = provider.ChatGPTUsageURL

type Browser = provider.Browser
type ChatGPTLoginOptions = provider.ChatGPTLoginOptions

func ValidChatGPTAccountID(id string) bool { return provider.ValidChatGPTAccountID(id) }

func LoginChatGPT(ctx context.Context, transport http.RoundTripper, browser Browser, options ChatGPTLoginOptions) (string, error) {
	return provider.LoginChatGPT(ctx, transport, browser, options)
}

func LogoutChatGPT(ctx context.Context, transport http.RoundTripper) (provider.ChatGPTLogout, error) {
	return provider.LogoutChatGPT(ctx, transport)
}

func ListChatGPTRegistrations() ([]string, string, error) {
	return provider.ListChatGPTRegistrations()
}

func SelectChatGPTRegistration(account string) error {
	return provider.SelectChatGPTRegistration(account)
}

// ListModels fetches a fresh catalog, without selecting an inference route.
func ListModels(ctx context.Context, endpoint string, transport http.RoundTripper) ([]provider.ListedModel, error) {
	if endpoint != "" {
		return provider.ListCustomModels(ctx, endpoint, transport)
	}
	return provider.ListChatGPTModels(ctx, transport)
}
