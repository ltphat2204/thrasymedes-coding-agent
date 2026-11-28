package session

import (
	"errors"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

// PlanProbeModel reuses route validation without opening a journal or workspace.
// The probe operation itself remains a later-ticket application capability.
func PlanProbeModel(cfg Config) (agent.Provider, error) {
	route, err := resolveRoute(cfg, "")
	if err != nil {
		return nil, err
	}
	return cfg.Dependencies.NewPlanModel(cfg.Model, "", route.account, cfg.Transport, func(current ...string) ([]string, error) {
		if textsafe.ContainsSecret(cfg.Model, current...) {
			return nil, errors.New("invalid ChatGPT model ID")
		}
		return append(route.secrets, current...), nil
	}), nil
}
