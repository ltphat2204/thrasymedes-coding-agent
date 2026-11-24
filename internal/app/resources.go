package app

import "thrasymedes/internal/infrastructure/guidance"

// ResourceReport describes the discovered guidance and its precedence.
type ResourceReport struct {
	Workspace    string       `json:"workspace"`
	Instructions Instructions `json:"instructions"`
	Skills       Skills       `json:"skills"`
}

type Instructions = guidance.Instructions
type Skills = guidance.Skills

// Resource and preference operations resolve the workspace from start (the
// current directory when empty).
func ExplainResources(start string) (ResourceReport, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return ResourceReport{}, err
	}
	instructions, err := guidance.LoadInstructions(workspace)
	if err != nil {
		return ResourceReport{}, err
	}
	skills, err := guidance.DiscoverSkills(workspace)
	if err != nil {
		return ResourceReport{}, err
	}
	return ResourceReport{Workspace: workspace, Instructions: instructions, Skills: skills}, nil
}

func ReadSkill(start, name, reference string) (string, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return "", err
	}
	return guidance.ReadSkill(workspace, name, reference)
}

type PreferenceFilters struct {
	Language, Task, Path, TaskFile string
}

type PreferenceSnapshot = guidance.PreferenceSnapshot

func ExplainPreferences(start string, filters PreferenceFilters) (PreferenceSnapshot, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return PreferenceSnapshot{}, err
	}
	prefs, err := guidance.LoadPreferences(workspace)
	if err != nil {
		return PreferenceSnapshot{}, err
	}
	if filters.TaskFile != "" {
		task, err := guidance.LoadTaskPreferences(filters.TaskFile)
		if err != nil {
			return PreferenceSnapshot{}, err
		}
		prefs = append(prefs, task...)
	}
	snapshot := guidance.ResolvePreferences(prefs, guidance.PreferenceContext{
		Workspace: workspace, Language: filters.Language, Task: filters.Task, Path: filters.Path,
	})
	_, _, snapshot.Decisions = snapshot.Compile(func(text string) string { return text })
	return snapshot, nil
}

func EditPreferences(start, layer, path string) error {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return err
	}
	return guidance.EditPreferences(workspace, layer, path)
}
