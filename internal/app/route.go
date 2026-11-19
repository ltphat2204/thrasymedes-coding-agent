package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/provider"
	"thrasymedes/internal/textsafe"
)

// resolvedRoute keeps adapter construction and route identity together at the
// application seam. Session setup and the broker do not select a fallback.
type resolvedRoute struct {
	provider, endpoint, account string
	model                       string // concrete model when selected by alias
	secrets                     []string
	credentialFingerprint       string
	newModel                    func(model string) agent.Provider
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
		if cfg.Resume {
			return resolvedRoute{}, errors.New("ChatGPT plan resume is not available in this slice; start a new session")
		}
		if !cfg.ExplicitModel || !validModel.MatchString(cfg.Model) {
			return resolvedRoute{}, errors.New("select a ChatGPT model with --model; see thras models list --provider chatgpt")
		}
		conn, err := provider.LoadChatGPTConnection(workspace)
		if err != nil {
			return resolvedRoute{}, err
		}
		token, err := conn.InferenceCredential()
		if err != nil {
			return resolvedRoute{}, err
		}
		secrets := conn.Secrets()
		if textsafe.ContainsSecret(cfg.Model, secrets...) {
			return resolvedRoute{}, errors.New("invalid ChatGPT model ID")
		}
		return resolvedRoute{
			provider: "chatgpt", endpoint: provider.ChatGPTEndpoint, account: conn.AccountID(), secrets: secrets,
			newModel: func(model string) agent.Provider {
				return provider.NewChatGPTResponses(model, token, cfg.Transport, secrets...)
			},
		}, nil
	default:
		return resolvedRoute{}, errors.New("unknown provider; choose openai or chatgpt")
	}
}
