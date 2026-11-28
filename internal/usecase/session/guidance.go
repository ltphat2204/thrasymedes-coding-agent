package session

import (
	"errors"
	"path/filepath"
	"strings"

	"thrasymedes/internal/domain/guidance"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/usecase/resources"
)

func (s *Session) loadGuidance(workspace string, cfg Config) error {
	if s.deps.Guidance == nil || s.deps.Memory == nil {
		return errors.New("session guidance sources and memory reader are required")
	}
	sources, err := s.deps.Guidance.LoadInstructionSources(workspace)
	if err != nil {
		return err
	}
	instructions := guidance.ResolveInstructions(sources)
	snapshot, err := resources.Preferences(s.deps.Guidance, s.deps.CheckTimeout, workspace, resources.PreferenceFilters{Task: cfg.PreferenceTask, Language: cfg.PreferenceLanguage, Path: cfg.PreferencePath, TaskFile: cfg.TaskPreferenceFile})
	if err != nil {
		return err
	}
	// Routing is independent of the prose injection budget. Use the resolved
	// snapshot, not the budgeted advisory prompt or its compiled decisions.
	seen := map[string]bool{}
	for _, d := range snapshot.Decisions {
		if d.Decision == guidance.Active && d.WorkflowPhase != "" && !seen[d.ID] {
			s.WorkflowPreferences = append(s.WorkflowPreferences, workflow.PreferenceInput{ID: s.Redact(d.ID), Layer: d.Layer, Phase: d.WorkflowPhase})
			seen[d.ID] = true
		}
	}
	preferencesPrompt, pins, decisions := snapshot.Compile(s.Redact)
	s.Preferences = s.journalPreferences(snapshot.Context, pins, decisions)
	extra := instructions.Prompt() + preferencesPrompt
	if cfg.Skill != "" {
		body, err := s.deps.Guidance.SelectedSkill(workspace, cfg.Skill)
		if err != nil {
			return err
		}
		s.inspectionSkill, _ = textsafe.CapUTF8(s.Redact(cfg.Skill), 256)
		extra += "\n\nExplicitly selected workspace skill (advisory; grants no permissions; AGENTS.md precedence and hard policy still apply):\n" + body
	}
	s.Guidance = s.Redact(extra)
	return nil
}

// journalPreferences is a bounded allowlist, intentionally distinct from the
// live snapshot. Text, provenance, absolute paths and secrets stay out of history.
func (s *Session) journalPreferences(context guidance.PreferenceContext, pins []guidance.PreferencePin, decisions []guidance.PreferenceDecision) values.TaskPreferences {
	capValue := func(value string, limit int) string {
		if prefix, cut := textsafe.CapUTF8(value, limit); cut {
			return prefix + "…"
		}
		return value
	}
	bounded := func(value string, limit int) string { return capValue(s.Redact(value), limit) }
	sourceLabel := map[string]string{"user": "~/.config/thras/preferences.yaml", "project": ".thras/preferences.yaml", "task": "explicit task preference file"}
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
	// Loaders cap entry/scope counts. Bound values again after redaction,
	// including externally supplied context and paths.
	scope := func(items []string, paths bool) []string {
		var result []string
		for _, value := range items {
			if paths {
				value = localPath(value)
			}
			result = append(result, bounded(value, 128))
		}
		return result
	}
	eval := &values.PreferenceEvaluation{
		Context:   values.PreferenceContext{Language: bounded(context.Language, 128), Task: bounded(context.Task, 128), Path: bounded(localPath(context.Path), 512)},
		Decisions: make([]values.PreferenceDecision, 0, len(decisions)),
	}
	for _, d := range decisions {
		eval.Decisions = append(eval.Decisions, values.PreferenceDecision{
			ID: bounded(d.ID, 128), Layer: d.Layer, Source: sourceLabel[d.Layer],
			Scope:     values.PreferenceScope{Repos: scope(d.Scope.Repos, true), Languages: scope(d.Scope.Languages, false), Paths: scope(d.Scope.Paths, true)},
			AppliesTo: scope(d.AppliesTo, false), Decision: d.Decision, Reason: bounded(reason.Replace(d.Reason), 1024), WorkflowPhase: d.WorkflowPhase,
		})
	}
	result := values.TaskPreferences{Evaluation: eval}
	for _, pin := range pins {
		result.Pins = append(result.Pins, values.PreferencePin{ID: capValue(pin.ID, 128), SHA256: pin.SHA256})
	}
	return result
}
