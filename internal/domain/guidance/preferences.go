package guidance

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"thrasymedes/internal/domain/workflow"
	"time"
)

const (
	Active        = "ACTIVE"
	Inapplicable  = "INAPPLICABLE"
	Conflicting   = "CONFLICTING"
	Unsatisfiable = "UNSATISFIABLE"
)

type PreferenceScope struct {
	Repos     []string `yaml:"repos" json:"repos,omitempty"`
	Languages []string `yaml:"languages" json:"languages,omitempty"`
	Paths     []string `yaml:"paths" json:"paths,omitempty"`
}
type Preference struct {
	ID              string          `yaml:"id" json:"id"`
	Text            string          `yaml:"text" json:"text"`
	Scope           PreferenceScope `yaml:"scope" json:"scope"`
	AppliesTo       []string        `yaml:"applies_to" json:"applies_to,omitempty"`
	Status          string          `yaml:"status" json:"declared_status,omitempty"`
	Provenance      string          `yaml:"provenance" json:"provenance,omitempty"`
	WorkflowPhase   workflow.Phase  `yaml:"workflow_phase" json:"workflow_phase,omitempty"`
	CheckTimeout    time.Duration   `yaml:"check_timeout" json:"check_timeout_ns,omitempty"`
	RequireApproval *bool           `yaml:"require_approval" json:"require_approval,omitempty"`
	Layer           string          `yaml:"-" json:"layer"`
	Source          string          `yaml:"-" json:"source"`
}
type PreferenceContext struct {
	Workspace string `json:"workspace"`
	Language  string `json:"language,omitempty"`
	Task      string `json:"task,omitempty"`
	Path      string `json:"path,omitempty"`
}
type PreferenceDecision struct {
	Preference
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}
type PreferenceSnapshot struct {
	Schema    string               `json:"schema"`
	Context   PreferenceContext    `json:"context"`
	Decisions []PreferenceDecision `json:"decisions"`
}

func matches(values []string, actual ...string) bool {
	if len(values) == 0 || slices.Contains(values, "*") {
		return true
	}
	for _, a := range actual {
		if a != "" && slices.Contains(values, a) {
			return true
		}
	}
	return false
}
func matchesPath(scopes []string, path string) bool {
	if len(scopes) == 0 || slices.Contains(scopes, "*") {
		return true
	}
	if !filepath.IsLocal(path) {
		return false
	}
	path = filepath.Clean(path)
	for _, scope := range scopes {
		scope = filepath.Clean(scope)
		if scope == "." || scope == path || strings.HasPrefix(path, scope+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// ResolvePreferences applies advisory policy against the broker's supplied hard cap.
func ResolvePreferences(entries []Preference, context PreferenceContext, checkTimeout time.Duration) PreferenceSnapshot {
	snapshot := PreferenceSnapshot{Schema: "thras.preference-snapshot/v1", Context: context, Decisions: []PreferenceDecision{}}
	groups := map[string][]int{}
	for _, p := range entries {
		decision := PreferenceDecision{Preference: p}
		switch {
		case p.Status == "inactive":
			decision.Decision, decision.Reason = Inapplicable, "explicitly inactive"
		case !matches(p.Scope.Repos, context.Workspace, filepath.Base(context.Workspace)) || !matches(p.Scope.Languages, context.Language) || !matches(p.AppliesTo, context.Task) || !matchesPath(p.Scope.Paths, context.Path):
			decision.Decision, decision.Reason = Inapplicable, "repo, language, path or task scope does not match"
		case p.CheckTimeout > checkTimeout:
			decision.Decision, decision.Reason = Unsatisfiable, fmt.Sprintf("requested check timeout %s exceeds hard broker cap %s", p.CheckTimeout, checkTimeout)
		case p.RequireApproval != nil && !*p.RequireApproval:
			decision.Decision, decision.Reason = Unsatisfiable, "preferences cannot bypass broker approval"
		default:
			decision.Decision, decision.Reason = Active, "scope matches; advisory only"
			if p.WorkflowPhase != "" {
				decision.Reason = "scope matches; structured workflow phase available for routing"
			}
			groups[p.ID] = append(groups[p.ID], len(snapshot.Decisions))
		}
		snapshot.Decisions = append(snapshot.Decisions, decision)
	}
	for _, indices := range groups {
		applyPreferenceConflicts(snapshot.Decisions, indices)
	}
	return snapshot
}
func equivalent(a, b Preference) bool {
	approval := func(v *bool) bool { return v == nil || *v }
	return strings.TrimSpace(a.Text) == strings.TrimSpace(b.Text) && a.WorkflowPhase == b.WorkflowPhase && a.CheckTimeout == b.CheckTimeout && approval(a.RequireApproval) == approval(b.RequireApproval)
}
func applyPreferenceConflicts(decisions []PreferenceDecision, indices []int) {
	var task []int
	for _, i := range indices {
		if decisions[i].Layer == "task" {
			task = append(task, i)
		}
	}
	contenders := indices
	if len(task) > 0 {
		contenders = task
	}
	for _, i := range indices {
		d := &decisions[i]
		var competing []string
		for _, j := range contenders {
			if i != j && !equivalent(d.Preference, decisions[j].Preference) {
				competing = append(competing, decisions[j].Layer+" "+decisions[j].Source)
			}
		}
		if len(competing) == 0 {
			continue
		}
		if len(task) > 0 && d.Layer != "task" {
			d.Decision, d.Reason = Inapplicable, "superseded by explicit task preference from "+strings.Join(competing, ", ")
		} else {
			d.Decision, d.Reason = Conflicting, "different applicable value for the same ID from "+strings.Join(competing, ", ")
		}
	}
}

type PreferencePin struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

// Compile returns advisory guidance, applied fingerprints, and final decisions,
// including entries omitted by the bounded advisory budget.
func (s PreferenceSnapshot) Compile(redact func(string) string) (string, []PreferencePin, []PreferenceDecision) {
	var out strings.Builder
	var pins []PreferencePin
	decisions := slices.Clone(s.Decisions)
	seen := map[string]bool{}
	budgetExhausted := false
	for i := range decisions {
		decision := &decisions[i]
		if decision.Decision != Active {
			continue
		}
		if seen[decision.ID] {
			decision.Decision, decision.Reason = Inapplicable, "duplicate of an applied preference"
			continue
		}
		line := redact(fmt.Sprintf("\n- %s (%s): %s", decision.ID, decision.Layer, decision.Text))
		if budgetExhausted || out.Len()+len(line) > 4096 {
			budgetExhausted = true
			decision.Decision, decision.Reason = Inapplicable, "omitted from advisory guidance due to the preference budget"
			continue
		}
		seen[decision.ID] = true
		out.WriteString(line)
		pins = append(pins, PreferencePin{ID: redact(decision.ID), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(line)))})
	}
	if out.Len() == 0 {
		return "", nil, decisions
	}
	return "\n\nAdvisory preferences (no policy or tool authority; explicit task intent wins on style):" + out.String(), pins, decisions
}
