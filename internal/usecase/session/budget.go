package session

import (
	"errors"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
)

type ContextLimit struct {
	Provider, Endpoint, Account, Model      string
	ContextWindow, OutputLimit, SoftPercent int
}

func LoadContextBudget(deps Dependencies, workspace string, header values.Header) (agent.ContextBudget, error) {
	limits, err := deps.LoadContextLimits(workspace)
	if err != nil {
		if header.Provider != "openai" || !errors.Is(err, deps.InvalidCustomConfig) || len(limits) != 0 {
			return agent.ContextBudget{}, err
		}
		limits = nil
	}
	endpoint, account := header.Endpoint, header.Account
	if header.Provider == "openai" {
		endpoint, account = ChatGPTEndpoint, header.CredentialFingerprint
	}
	budget := agent.ContextBudget{InputLimit: agent.DefaultInputLimit, SoftPercent: 75}
	budget.Source = budget.LimitSource()
	found := false
	for _, entry := range limits {
		if entry.Provider != header.Provider || entry.Endpoint != endpoint || entry.Account != account || entry.Model != header.Model {
			continue
		}
		if found {
			return agent.ContextBudget{}, errors.New("duplicate context limits for the exact model route in trusted user configuration")
		}
		framing := agent.ContextFramingReserve
		if entry.OutputLimit <= 0 || entry.ContextWindow <= framing || entry.OutputLimit >= entry.ContextWindow-framing || entry.SoftPercent < 0 || entry.SoftPercent > 100 {
			return agent.ContextBudget{}, errors.New("invalid context_window, output_limit or soft_percent for the exact model route in trusted user configuration")
		}
		found = true
		budget = agent.ContextBudget{InputLimit: entry.ContextWindow - framing - entry.OutputLimit, OutputReserve: entry.OutputLimit, FramingReserve: framing, SoftPercent: entry.SoftPercent, Source: "trusted user configuration (~/.config/thras/config.yaml)"}
		if budget.SoftPercent == 0 {
			budget.SoftPercent = 75
		}
	}
	return budget, nil
}
