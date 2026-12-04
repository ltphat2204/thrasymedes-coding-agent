package session

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"thrasymedes/internal/domain/textsafe"

	"thrasymedes/internal/usecase/agent"
)

// SetupPlanAccount checks the active connection locally without picking a model or renewing credentials.
func SetupPlanAccount(cfg Config) string {
	if cfg.Dependencies.CanonicalWorkspace == nil || cfg.Dependencies.LoadPlanConnection == nil {
		return ""
	}
	workspace, err := cfg.Dependencies.CanonicalWorkspace(cfg.Workspace)
	if err != nil {
		return ""
	}
	conn, err := cfg.Dependencies.LoadPlanConnection(workspace)
	if err != nil || conn.RequirePlan() != nil || textsafe.ContainsSecret(workspace, conn.Secrets()...) {
		return ""
	}
	return conn.AccountID()
}

func resolveChatGPT(cfg Config, workspace string) (resolvedRoute, error) {
	if cfg.Saved == nil && (!cfg.ExplicitModel || !validModel.MatchString(cfg.Model)) {
		return resolvedRoute{}, errors.New("select a ChatGPT model with --model; see thras models list --provider chatgpt")
	}
	if cfg.Saved != nil && (!validModel.MatchString(cfg.Model) || cfg.Saved.Endpoint != ChatGPTEndpoint || !cfg.Dependencies.ValidPlanAccount(cfg.Saved.Account)) {
		return resolvedRoute{}, errModelRoute
	}
	conn, err := cfg.Dependencies.LoadPlanConnection(workspace)
	if err != nil {
		return resolvedRoute{}, routePrerequisiteError{err}
	}
	if cfg.Saved != nil && cfg.Saved.Account != conn.AccountID() {
		return resolvedRoute{}, fmt.Errorf("session belongs to a different ChatGPT account; switch manually to the original account with thras accounts use openai --account %s, then resume again (reauthorize with thras accounts login openai --account %s if needed)", cfg.Saved.Account, cfg.Saved.Account)
	}
	if cfg.startupPlanAccount != "" && cfg.startupPlanAccount != conn.AccountID() {
		return resolvedRoute{}, routePrerequisiteError{fmt.Errorf("saved default belongs to a different ChatGPT account; select %s with thras accounts use openai --account %s, or explicitly complete setup with another account", cfg.startupPlanAccount, cfg.startupPlanAccount)}
	}
	if err := conn.RequirePlan(); err != nil {
		return resolvedRoute{}, routePrerequisiteError{err}
	}
	secrets := conn.Secrets()
	if textsafe.ContainsSecret(cfg.Model, secrets...) {
		return resolvedRoute{}, errors.New("invalid ChatGPT model ID")
	}
	account := conn.AccountID()
	return resolvedRoute{
		provider: "chatgpt", endpoint: ChatGPTEndpoint, account: account, model: cfg.Model, secrets: secrets,
		prepareModel: func(ctx context.Context, s *Session) (agent.Provider, error) {
			current, err := cfg.Dependencies.PreparePlanConnection(ctx, workspace, account, cfg.Transport)
			if err != nil {
				return nil, err
			}
			if _, err := s.protectChatGPTSecrets(current.Secrets()...); err != nil {
				return nil, err
			}
			return cfg.Dependencies.NewPlanModel(cfg.Model, workspace, account, cfg.Transport, s.protectChatGPTSecrets), nil
		},
	}, nil
}

func (s *Session) protectChatGPTSecrets(secrets ...string) ([]string, error) {
	if textsafe.ContainsSecret(s.Log.Metadata().Workspace, secrets...) || textsafe.ContainsSecret(s.Log.Metadata().Model, secrets...) {
		return nil, errors.New("session route contains private ChatGPT data; choose a different workspace or model")
	}
	if err := s.Tools.ProtectSecrets(secrets...); err != nil {
		return nil, err
	}
	for _, secret := range secrets {
		if secret != "" && !slices.Contains(s.Secrets, secret) {
			s.Secrets = append(s.Secrets, secret)
		}
	}
	return s.Secrets, nil
}
