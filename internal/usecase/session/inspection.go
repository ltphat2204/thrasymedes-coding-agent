package session

import (
	"errors"
	"sort"
	"strings"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

// InspectionDependencies supplies local-only reads. No inference or credential
// resolver is needed to explain context, inspect a trace, or carry a handoff.
type InspectionDependencies struct {
	ReadHandoff   func(string) (values.Handoff, error)
	ReadCodeTrace func(string) (CodeTrace, error)
	ContextTools  func(string, Journal) ([]agent.Tool, error)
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

// OpenInspection preserves the exact-directory identity and append-locked
// source semantics of context explanation and handoff save, without resuming.
func OpenInspection(deps Dependencies, workspace, id string) (Journal, string, error) {
	if deps.CanonicalExactWorkspace == nil || deps.InspectWorkspace == nil || deps.OpenJournal == nil || deps.VerifyWorkspace == nil {
		return nil, "", errors.New("session inspection dependencies are required")
	}
	workspace, err := deps.CanonicalExactWorkspace(workspace)
	if err != nil {
		return nil, "", err
	}
	identity, err := deps.InspectWorkspace(workspace)
	if err != nil {
		return nil, "", err
	}
	journal, err := deps.OpenJournal(id, identity)
	if err != nil {
		return nil, "", err
	}
	if err = deps.VerifyWorkspace(journal.Metadata(), workspace, identity); err != nil {
		journal.Close()
		return nil, "", err
	}
	return journal, workspace, nil
}

func ExplainWorkspaceContext(deps Dependencies, inspection InspectionDependencies, workspace, id string) (ContextExplanation, error) {
	var out ContextExplanation
	log, workspace, err := OpenInspection(deps, workspace, id)
	if err != nil {
		return out, err
	}
	defer log.Close()
	budget, err := LoadContextBudget(deps, workspace, log.Metadata())
	if err != nil {
		return out, err
	}
	history, _, err := log.History()
	if err != nil {
		return out, err
	}
	if inspection.ContextTools == nil {
		return out, errors.New("context schema capability is required")
	}
	schemas, err := inspection.ContextTools(workspace, log)
	if err != nil {
		return out, err
	}
	view, err := evidenceView(log)
	if err != nil {
		return out, err
	}
	checkpoints, err := view.CompactionCheckpoints()
	if err != nil {
		return out, err
	}
	out = ContextExplanation{SessionID: id, Budget: budget, SoftLimit: budget.SoftLimit(), SummaryVersions: []string{}, EstimateNote: "Stored context only; excludes a new instruction and the Code Mode schema, whose availability is verified at runtime."}
	if budget.OutputReserve > 0 {
		out.OutputLimitMode = "provider request cap and local reserve"
		if log.Metadata().Provider == "chatgpt" {
			out.OutputLimitMode = "local reserve only; ChatGPT plan does not accept a request cap"
		}
	}
	for _, checkpoint := range checkpoints {
		out.SummaryVersions = append(out.SummaryVersions, checkpoint.ID)
	}
	for kind, size := range agent.InputContributors(agent.ModelRequest{Instructions: agent.CodingInstructions, History: history, Tools: schemas}) {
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

func SaveWorkspaceHandoff(deps Dependencies, workspace, source, decisions, next string, checks []string, key string) (string, error) {
	if source == "" {
		return "", errors.New("provide the source session ID")
	}
	log, _, err := OpenInspection(deps, workspace, source)
	if err != nil {
		return "", err
	}
	defer log.Close()
	view, err := evidenceView(log)
	if err != nil {
		return "", err
	}
	key = strings.TrimSpace(key)
	return view.SaveHandoff(textsafe.Redact(decisions, key), textsafe.Redact(next, key), checks)
}

func ShowHandoff(deps InspectionDependencies, id string) (values.Handoff, error) {
	if deps.ReadHandoff == nil {
		return values.Handoff{}, errors.New("handoff inspection capability is required")
	}
	return deps.ReadHandoff(id)
}
func InspectCodeTrace(deps InspectionDependencies, id string) (CodeTrace, error) {
	if deps.ReadCodeTrace == nil {
		return CodeTrace{}, errors.New("trace inspection capability is required")
	}
	return deps.ReadCodeTrace(id)
}
