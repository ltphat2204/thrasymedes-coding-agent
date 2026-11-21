package app

import (
	"thrasymedes/internal/guidance"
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
	preferencesPrompt, pins := snapshot.Compile(s.redact)
	s.preferencePins = pins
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
