package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"thrasymedes/internal/domain/textsafe"
)

// ListedModel is discovery data, not proof of protocol or tool support.
type ListedModel struct {
	ID, DisplayName string
}

func ListChatGPTModels(ctx context.Context, transport http.RoundTripper) ([]ListedModel, error) {
	return listChatGPTAccountModels(ctx, transport, "")
}

func listChatGPTAccountModels(ctx context.Context, transport http.RoundTripper, account string) ([]ListedModel, error) {
	conn, unlock, err := acquireChatGPTCredential(ctx, "", account, transport)
	if err != nil {
		return nil, err
	}
	defer unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ChatGPTEndpoint+"/models", nil)
	if err != nil {
		return nil, errors.New("could not prepare ChatGPT model catalog request")
	}
	req.Header.Set("Authorization", "Bearer "+conn.AccessToken)
	res, err := chatGPTHTTPClient(chatGPTDispatch{transport, unlock}).Do(req)
	if err != nil {
		return nil, errors.New("ChatGPT model catalog request failed; check connectivity")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, chatGPTRejection(res.StatusCode, "", "", "", "model catalog")
	}
	invalid := errors.New("ChatGPT returned an invalid model catalog")
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, invalid
	}
	var catalog struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if json.Unmarshal(body, &catalog) != nil || catalog.Models == nil {
		return nil, invalid
	}
	var models []ListedModel
	for _, model := range catalog.Models {
		if model.Visibility != "list" {
			continue
		}
		if model.Slug == "" || strings.IndexFunc(model.Slug, func(r rune) bool { return !unicode.IsGraphic(r) || unicode.IsSpace(r) }) >= 0 || conn.redact(model.Slug) != model.Slug {
			return nil, invalid
		}
		name := strings.Map(func(r rune) rune {
			if !unicode.IsGraphic(r) {
				return ' '
			}
			return r
		}, conn.redact(model.DisplayName))
		models = append(models, ListedModel{ID: model.Slug, DisplayName: strings.TrimSpace(name)})
	}
	return models, nil
}

func (c *ChatGPTConnection) redact(s string) string { return textsafe.Redact(s, c.Secrets()...) }

func chatGPTRejection(status int, code, param, detail, operation string) error {
	var message string
	// Classify the documented structured codes before generic HTTP admission
	// failures. Never echo the provider's untrusted detail or arbitrary code.
	switch code {
	case "subscription_sharing_user_not_eligible":
		message = "ChatGPT plan usage is not available for the selected account, workspace or policy"
	case "subscription_sharing_usage_limit_exceeded", "rate_limit_exceeded", "insufficient_quota":
		message = "ChatGPT plan usage limit reached; manage usage at " + ChatGPTUsageURL
	case "subscription_sharing_usage_unavailable", "subscription_sharing_user_unavailable":
		message = "ChatGPT plan usage is temporarily unavailable; try again later"
	case "subscription_sharing_unsupported_capability":
		message = "ChatGPT plan does not support the requested Responses capability; choose a compatible model"
	case "subscription_sharing_route_not_supported":
		message = "ChatGPT plan preview does not support the selected request route"
	case "subscription_sharing_invalid_user", "chatpass_v2_scope_not_authorized", "chatpass_v2_invalid_authorization_context", "invalid_api_key":
		message = "ChatGPT denied authorization; check the selected account and plan permission"
	default:
		switch {
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			message = "ChatGPT " + operation + " denied authorization; check the selected account, plan permission and preview access"
		case status == http.StatusServiceUnavailable:
			message = "ChatGPT plan " + operation + " unavailable or not enabled for this preview; try again later"
		case status == http.StatusTooManyRequests:
			message = "ChatGPT plan usage limit reached; manage usage at " + ChatGPTUsageURL
		case operation == "model catalog":
			message = "ChatGPT model catalog request failed; no live models could be listed"
		default:
			message = rejection(status, code, param, detail).Error()
		}
	}
	if status != 0 {
		return fmt.Errorf("%s (HTTP %d)", message, status)
	}
	return errors.New(message)
}
