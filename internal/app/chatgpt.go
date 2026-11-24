package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/usecase/agent"
)

func resolveChatGPT(cfg Config, workspace string) (resolvedRoute, error) {
	if cfg.saved == nil && (!cfg.ExplicitModel || !validModel.MatchString(cfg.Model)) {
		return resolvedRoute{}, errors.New("select a ChatGPT model with --model; see thras models list --provider chatgpt")
	}
	if cfg.saved != nil && (!validModel.MatchString(cfg.Model) || cfg.saved.Endpoint != provider.ChatGPTEndpoint || !provider.ValidChatGPTAccountID(cfg.saved.Account)) {
		return resolvedRoute{}, errModelRoute
	}
	conn, err := provider.LoadChatGPTConnection(workspace)
	if err != nil {
		return resolvedRoute{}, err
	}
	if cfg.saved != nil && cfg.saved.Account != conn.AccountID() {
		return resolvedRoute{}, fmt.Errorf("session belongs to a different ChatGPT account; switch manually to the original account with thras accounts use openai --account %s, then resume again (reauthorize with thras accounts login openai --account %s if needed)", cfg.saved.Account, cfg.saved.Account)
	}
	if err := conn.RequirePlan(); err != nil {
		return resolvedRoute{}, err
	}
	secrets := conn.Secrets()
	if textsafe.ContainsSecret(cfg.Model, secrets...) {
		return resolvedRoute{}, errors.New("invalid ChatGPT model ID")
	}
	account := conn.AccountID()
	return resolvedRoute{
		provider: "chatgpt", endpoint: provider.ChatGPTEndpoint, account: account, model: cfg.Model, secrets: secrets,
		prepareModel: func(ctx context.Context, s *Session) (agent.Provider, error) {
			current, err := provider.PrepareChatGPTConnection(ctx, workspace, account, cfg.Transport)
			if err != nil {
				return nil, err
			}
			if _, err := s.protectChatGPTSecrets(current.Secrets()...); err != nil {
				return nil, err
			}
			return provider.NewPinnedChatGPTModel(cfg.Model, workspace, account, cfg.Transport, s.protectChatGPTSecrets), nil
		},
	}, nil
}

func (s *Session) protectChatGPTSecrets(secrets ...string) ([]string, error) {
	if textsafe.ContainsSecret(s.log.Header.Workspace, secrets...) || textsafe.ContainsSecret(s.log.Header.Model, secrets...) {
		return nil, errors.New("session route contains private ChatGPT data; choose a different workspace or model")
	}
	if err := s.tools.ProtectSecrets(secrets...); err != nil {
		return nil, err
	}
	for _, secret := range secrets {
		if secret != "" && !slices.Contains(s.secrets, secret) {
			s.secrets = append(s.secrets, secret)
		}
	}
	return s.secrets, nil
}
