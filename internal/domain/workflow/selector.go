// Package workflow selects an engineering path without calling a provider or
// changing tool authority. A runner can consume the ordered phase nodes later.
package workflow

import (
	"regexp"
	"strings"
)

type Phase string

const (
	Investigation Phase = "code-investigation"
	Align         Phase = "grill"
	Spec          Phase = "spec"
	Tickets       Phase = "tickets"
	Implement     Phase = "implement"
	Review        Phase = "review"
	QA            Phase = "qa"
)

var phaseOrder = [...]Phase{Investigation, Align, Spec, Tickets, Implement, Review, QA}

// OptionalPhase is the allowlist for structured preference values.
func OptionalPhase(p Phase) bool {
	for _, phase := range phaseOrder {
		if p == phase {
			return p != Implement
		}
	}
	return false
}

// PhaseNode distinguishes optional process from required work. A direct
// override may remove the former, never the latter.
type PhaseNode struct {
	Phase    Phase `json:"phase"`
	Optional bool  `json:"optional"`
}

type PreferenceInput struct {
	ID    string `json:"id"`
	Layer string `json:"layer"`
	Phase Phase  `json:"phase"`
}

type Decision struct {
	Schema           string            `json:"schema"`
	SelectionVersion string            `json:"selection_version"`
	Phases           []PhaseNode       `json:"phases"`
	Posture          string            `json:"posture"`
	Reasons          []string          `json:"reasons"`
	PreferenceInputs []PreferenceInput `json:"preference_inputs"`
	Override         string            `json:"user_override,omitempty"`
	Skipped          []Phase           `json:"skipped_optional_phases,omitempty"`
}

var word = regexp.MustCompile(`[a-z0-9]+`)

// Select takes task signals and only applicable structured preferences. The
// returned phases are a selection, not evidence of execution or approval.
func Select(prompt, task, path, mode string, preferences []PreferenceInput) Decision {
	d := Decision{Schema: "thras.workflow-decision/v1", SelectionVersion: "deterministic/v1",
		Posture: "standard", PreferenceInputs: []PreferenceInput{}}
	words := make(map[string]bool)
	for _, w := range word.FindAllString(strings.ToLower(prompt+" "+task+" "+path), -1) {
		words[w] = true
	}
	has := func(values ...string) bool {
		for _, v := range values {
			if words[v] {
				return true
			}
		}
		return false
	}
	selected := map[Phase]bool{Implement: true}
	large := has("feature", "rewrite", "redesign") || (words["multi"] && has("ticket", "session"))
	ambiguous := has("ambiguous", "unclear", "clarify", "tradeoffs")
	feasibility := has("feasibility", "investigate", "investigation", "prototype")
	observation := has("investigate", "investigation", "feasibility") &&
		!has("implement", "fix", "edit", "modify", "add", "update", "refactor", "remove", "patch", "change", "build", "rewrite", "resolve") &&
		!has("spec", "specification", "tickets", "prototype")
	risky := has("migration", "migrations", "production", "credential", "credentials", "secret", "secrets", "auth", "authentication", "authorization", "payments", "destructive")
	switch {
	case risky:
		d.Posture = "controlled"
		d.Reasons = append(d.Reasons, "sensitive task signal selects controlled posture")
	case !large && !ambiguous && !feasibility && has("typo", "typos", "spelling", "whitespace"):
		d.Posture = "focused"
		d.Reasons = append(d.Reasons, "small edit signal selects focused posture")
	default:
		d.Reasons = append(d.Reasons, "no focused or controlled signal; standard posture")
	}
	if large && !observation {
		selected[Align], selected[Spec], selected[Tickets], selected[Review], selected[QA] = true, true, true, true, true
		d.Reasons = append(d.Reasons, "large change signal selects alignment, specification, tickets, review and QA")
	}
	if ambiguous {
		selected[Align], selected[Review] = true, true
		d.Reasons = append(d.Reasons, "uncertainty signal selects alignment and review")
	}
	if feasibility {
		selected[Investigation] = true
		d.Reasons = append(d.Reasons, "feasibility signal selects code investigation")
	}
	for _, p := range preferences {
		if OptionalPhase(p.Phase) {
			selected[p.Phase] = true
			d.PreferenceInputs = append(d.PreferenceInputs, p)
		}
	}
	if len(d.PreferenceInputs) > 0 {
		d.Reasons = append(d.Reasons, "active structured preferences request optional phases")
	}
	// An explicit investigation request is observational unless the task also
	// asks for a change or selects specification/ticket decomposition.
	if mode != "direct" && observation && !selected[Spec] && !selected[Tickets] {
		delete(selected, Implement)
		d.Reasons = append(d.Reasons, "explicit investigation without a requested change is read-only")
	}
	if len(selected) == 1 && selected[Implement] {
		d.Reasons = append(d.Reasons, "no optional phases selected; start with one implementation unit")
	}
	if mode == "direct" {
		d.Override = mode
		d.Reasons = append(d.Reasons, "direct override skips optional phases without changing posture or tool policy")
	}
	for _, phase := range phaseOrder {
		if !selected[phase] {
			continue
		}
		optional := OptionalPhase(phase)
		if optional && d.Override == "direct" {
			d.Skipped = append(d.Skipped, phase)
			continue
		}
		d.Phases = append(d.Phases, PhaseNode{Phase: phase, Optional: optional})
	}
	return d
}
