package resources

import (
	"errors"
	"thrasymedes/internal/domain/guidance"
	values "thrasymedes/internal/domain/session"
	"time"
)

type ResourceReport struct {
	Workspace    string                `json:"workspace"`
	Instructions guidance.Instructions `json:"instructions"`
	Skills       guidance.Skills       `json:"skills"`
}
type PreferenceFilters struct{ Language, Task, Path, TaskFile string }

func (d Dependencies) workspace(start string) (string, error) {
	if d.Workspace == nil {
		return "", errors.New("resource workspace dependency is required")
	}
	return d.Workspace(start)
}

func ExplainResources(d Dependencies, start string) (ResourceReport, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return ResourceReport{}, err
	}
	sources, err := d.Sources.LoadInstructionSources(workspace)
	if err != nil {
		return ResourceReport{}, err
	}
	skills, err := d.Skills.DiscoverSkills(workspace)
	if err != nil {
		return ResourceReport{}, err
	}
	return ResourceReport{Workspace: workspace, Instructions: guidance.ResolveInstructions(sources), Skills: skills}, nil
}
func ReadSkill(d Dependencies, start, name, reference string) (string, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return "", err
	}
	return d.Skills.ReadSkill(workspace, name, reference)
}

// Preferences resolves the same live data for CLI explanation and session use.
// Task preferences are ephemeral and never written back to the durable sources.
func Preferences(sources GuidanceSources, checkTimeout time.Duration, workspace string, filters PreferenceFilters) (guidance.PreferenceSnapshot, error) {
	prefs, err := sources.LoadPreferences(workspace)
	if err != nil {
		return guidance.PreferenceSnapshot{}, err
	}
	if filters.TaskFile != "" {
		task, err := sources.LoadTaskPreferences(filters.TaskFile)
		if err != nil {
			return guidance.PreferenceSnapshot{}, err
		}
		prefs = append(prefs, task...)
	}
	return guidance.ResolvePreferences(prefs, guidance.PreferenceContext{Workspace: workspace, Language: filters.Language, Task: filters.Task, Path: filters.Path}, checkTimeout), nil
}
func ExplainPreferences(d Dependencies, start string, filters PreferenceFilters) (guidance.PreferenceSnapshot, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return guidance.PreferenceSnapshot{}, err
	}
	snapshot, err := Preferences(d.Sources, d.CheckTimeout, workspace, filters)
	if err != nil {
		return guidance.PreferenceSnapshot{}, err
	}
	_, _, snapshot.Decisions = snapshot.Compile(func(text string) string { return text })
	return snapshot, nil
}
func EditPreferences(d Dependencies, start, layer, path string) error {
	workspace, err := d.workspace(start)
	if err != nil {
		return err
	}
	return d.EditPreferences(workspace, layer, path)
}
func ExplainSessionPreferences(d Dependencies, start, id string) (values.PreferenceHistory, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return values.PreferenceHistory{}, err
	}
	task, err := d.History(workspace, id)
	if err != nil {
		return values.PreferenceHistory{}, err
	}
	report := values.PreferenceHistory{Schema: "thras.preference-history/v1", SessionID: id, Pins: []values.PreferencePin{}, Status: "not_evaluated", Message: "No task start is recorded for this session."}
	if task.TaskID == "" {
		return report, nil
	}
	report.TaskID = task.TaskID
	report.Pins = append(report.Pins, task.Preferences.Pins...)
	if task.Preferences.Evaluation == nil {
		report.Status, report.Message = "legacy", "Preference decisions were not journaled for this turn; only recorded applied pins are available."
	} else {
		report.Status, report.Message = "recorded", ""
		report.PreferenceEvaluation = task.Preferences.Evaluation
	}
	return report, nil
}
