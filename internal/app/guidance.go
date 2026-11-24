package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/infrastructure/session"
)

func (s *Session) loadGuidance(workspace string, cfg Config) error {
	instructions, err := guidance.LoadInstructions(workspace)
	if err != nil {
		return err
	}
	preferences, err := guidance.LoadPreferences(workspace)
	if err != nil {
		return err
	}
	if cfg.TaskPreferenceFile != "" {
		task, err := guidance.LoadTaskPreferences(cfg.TaskPreferenceFile)
		if err != nil {
			return err
		}
		preferences = append(preferences, task...)
	}
	snapshot := guidance.ResolvePreferences(preferences, guidance.PreferenceContext{Workspace: workspace, Task: cfg.PreferenceTask, Language: cfg.PreferenceLanguage, Path: cfg.PreferencePath})
	// Routing is independent of the prose injection budget. Use the resolved
	// snapshot, not the budgeted advisory prompt or its compiled decisions.
	seen := map[string]bool{}
	for _, d := range snapshot.Decisions {
		if d.Decision == guidance.Active && d.WorkflowPhase != "" && !seen[d.ID] {
			s.workflowPreferences = append(s.workflowPreferences, workflow.PreferenceInput{ID: s.redact(d.ID), Layer: d.Layer, Phase: d.WorkflowPhase})
			seen[d.ID] = true
		}
	}
	preferencesPrompt, pins, decisions := snapshot.Compile(s.redact)
	s.preferences = s.journalPreferences(snapshot.Context, pins, decisions)
	extra := instructions.Prompt() + preferencesPrompt
	if cfg.Skill != "" {
		body, err := guidance.SelectedSkill(workspace, cfg.Skill)
		if err != nil {
			return err
		}
		extra += "\n\nExplicitly selected workspace skill (advisory; grants no permissions; AGENTS.md precedence and hard policy still apply):\n" + body
	}
	s.guidance = s.redact(extra)
	return nil
}

func (s *Session) journalPreferences(context guidance.PreferenceContext, pins []guidance.PreferencePin, decisions []guidance.PreferenceDecision) session.TaskPreferences {
	capValue := func(value string, limit int) string {
		if prefix, cut := textsafe.CapUTF8(value, limit); cut {
			return prefix + "…"
		}
		return value
	}
	bounded := func(value string, limit int) string { return capValue(s.redact(value), limit) }
	sourceLabel := map[string]string{
		"user": "~/.config/thras/preferences.yaml", "project": ".thras/preferences.yaml", "task": "explicit task preference file",
	}
	var sources []string
	for _, d := range decisions {
		if d.Source != "" {
			sources = append(sources, d.Layer+" "+d.Source, d.Layer+" "+sourceLabel[d.Layer])
		}
	}
	reason := strings.NewReplacer(sources...)
	localPath := func(value string) string {
		if filepath.IsAbs(value) {
			if value == context.Workspace {
				return "[current workspace]"
			}
			return "[absolute path omitted]"
		}
		return value
	}
	// The loader caps entries and scope list sizes. Cap individual values
	// after redaction as well, including externally supplied context and paths.
	scope := func(values []string, paths bool) []string {
		var result []string
		for _, value := range values {
			if paths {
				value = localPath(value)
			}
			result = append(result, bounded(value, 128))
		}
		return result
	}
	eval := &session.PreferenceEvaluation{
		Context: session.PreferenceContext{
			Language: bounded(context.Language, 128), Task: bounded(context.Task, 128), Path: bounded(localPath(context.Path), 512),
		},
		Decisions: make([]session.PreferenceDecision, 0, len(decisions)),
	}
	for _, d := range decisions {
		eval.Decisions = append(eval.Decisions, session.PreferenceDecision{
			ID: bounded(d.ID, 128), Layer: d.Layer, Source: sourceLabel[d.Layer],
			Scope:     session.PreferenceScope{Repos: scope(d.Scope.Repos, true), Languages: scope(d.Scope.Languages, false), Paths: scope(d.Scope.Paths, true)},
			AppliesTo: scope(d.AppliesTo, false), Decision: d.Decision, Reason: bounded(reason.Replace(d.Reason), 1024), WorkflowPhase: d.WorkflowPhase,
		})
	}
	result := session.TaskPreferences{Evaluation: eval}
	for _, pin := range pins {
		result.Pins = append(result.Pins, session.PreferencePin{ID: capValue(pin.ID, 128), SHA256: pin.SHA256})
	}
	return result
}

// PreferenceHistory is the latest recorded preference evaluation for a session.
type PreferenceHistory = session.PreferenceHistory

// ExplainSessionPreferences inspects the journal without opening a provider,
// loading preferences, or acquiring a session writer lock.
func ExplainSessionPreferences(start, id string) (PreferenceHistory, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return PreferenceHistory{}, err
	}
	identity, err := os.Stat(workspace)
	if err != nil {
		return PreferenceHistory{}, errors.New("could not identify the workspace directory")
	}
	header, report, err := session.InspectPreferences(id, identity)
	if err != nil {
		return PreferenceHistory{}, err
	}
	if err := checkWorkspace(header, workspace, identity); err != nil {
		return PreferenceHistory{}, err
	}
	return report, nil
}
