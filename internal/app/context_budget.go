package app

import (
	"errors"
	"os"
	"path/filepath"
	"sort"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

func LoadContextBudget(workspace string, header session.Header) (agent.ContextBudget, error) {
	cfg, err := provider.LoadCustomConfig(workspace)
	if err != nil {
		if header.Provider != "openai" || !errors.Is(err, provider.ErrInvalidCustomConfig) || len(cfg.ContextLimits) != 0 {
			return agent.ContextBudget{}, err
		}
		// Legacy default API-key routing tolerates malformed ambient custom config.
		cfg = &provider.CustomConfig{}
	}
	endpoint, account := header.Endpoint, header.Account
	if header.Provider == "openai" {
		endpoint, account = provider.ChatGPTEndpoint, header.CredentialFingerprint
	}
	budget := agent.ContextBudget{InputLimit: agent.DefaultInputLimit, SoftPercent: 75}
	budget.Source = budget.LimitSource()
	found := false
	for _, entry := range cfg.ContextLimits {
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

type ContextContributor struct {
	Kind           string `json:"kind"`
	EstimatedInput int    `json:"estimated_input"`
}

type ContextExplanation struct {
	SessionID           string               `json:"session_id"`
	Budget              agent.ContextBudget  `json:"budget"`
	SoftLimit           int                  `json:"soft_limit"`
	EstimatedInput      int                  `json:"estimated_input"`
	LargestContributors []ContextContributor `json:"largest_contributors"`
	SummaryVersions     []string             `json:"summary_versions"`
	EstimateNote        string               `json:"estimate_note"`
	OutputLimitMode     string               `json:"output_limit_mode,omitempty"`
}

func ExplainContext(id string) (ContextExplanation, error) {
	return ExplainWorkspaceContext("", id)
}

// ExplainWorkspaceContext reads only local state and does not resolve provider
// credentials. The workspace is exact, or the current directory when empty.
func ExplainWorkspaceContext(workspace, id string) (ContextExplanation, error) {
	var out ContextExplanation
	workspace, err := filepath.Abs(workspace)
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil {
		return out, err
	}
	identity, err := os.Stat(workspace)
	if err != nil {
		return out, err
	}
	log, err := session.Open(id, identity)
	if err != nil {
		return out, err
	}
	defer log.Close()
	if err = checkWorkspace(log.Header, workspace, identity); err != nil {
		return out, err
	}
	budget, err := LoadContextBudget(workspace, log.Header)
	if err != nil {
		return out, err
	}
	history, _, err := log.History()
	if err != nil {
		return out, err
	}
	tools, err := broker.Open(workspace, "")
	if err != nil {
		return out, err
	}
	defer tools.Close()
	tools.SetSessionLog(log)
	if err = tools.SetNPMChecks(log.Header.NPMChecks); err != nil {
		return out, err
	}
	schemas := tools.Tools()
	if !tools.HasProjectChecks() && log.Header.CheckDigest != "" {
		schemas = append(schemas, tools.CheckDefinition())
	}
	sizes := agent.InputContributors(agent.ModelRequest{Instructions: agent.CodingInstructions, History: history, Tools: schemas})
	checkpoints, err := log.CompactionCheckpoints()
	if err != nil {
		return out, err
	}
	out = ContextExplanation{SessionID: id, Budget: budget, SoftLimit: budget.SoftLimit(), SummaryVersions: []string{},
		EstimateNote: "Stored context only; excludes a new instruction and the Code Mode schema, whose availability is verified at runtime."}
	if budget.OutputReserve > 0 {
		out.OutputLimitMode = "provider request cap and local reserve"
		if log.Header.Provider == "chatgpt" {
			out.OutputLimitMode = "local reserve only; ChatGPT plan does not accept a request cap"
		}
	}
	for _, checkpoint := range checkpoints {
		out.SummaryVersions = append(out.SummaryVersions, checkpoint.ID)
	}
	for kind, size := range sizes {
		out.LargestContributors = append(out.LargestContributors, ContextContributor{kind, size})
		out.EstimatedInput += size
	}
	sort.Slice(out.LargestContributors, func(i, j int) bool {
		a, b := out.LargestContributors[i], out.LargestContributors[j]
		if a.EstimatedInput == b.EstimatedInput {
			return a.Kind < b.Kind
		}
		return a.EstimatedInput > b.EstimatedInput
	})
	return out, nil
}
