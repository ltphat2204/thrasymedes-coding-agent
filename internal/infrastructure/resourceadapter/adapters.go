// Package resourceadapter binds trusted guidance and project-memory I/O to the
// narrow ports consumed by resources and live sessions. It owns no precedence,
// preference compilation, recall ranking or model-facing evidence policy.
package resourceadapter

import (
	"errors"
	"os"

	values "thrasymedes/internal/domain/guidance"
	"thrasymedes/internal/domain/memory"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/infrastructure/projectmemory"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/resources"
)

type Sources struct{}

func (Sources) LoadInstructionSources(workspace string) ([]values.InstructionSource, error) {
	return guidance.LoadInstructionSources(workspace)
}
func (Sources) LoadPreferences(workspace string) ([]values.Preference, error) {
	return guidance.LoadPreferences(workspace)
}
func (Sources) LoadTaskPreferences(path string) ([]values.Preference, error) {
	return guidance.LoadTaskPreferences(path)
}
func (Sources) SelectedSkill(workspace, name string) (string, error) {
	return guidance.SelectedSkill(workspace, name)
}
func (Sources) ReadSkill(workspace, name, reference string) (string, error) {
	return guidance.ReadSkill(workspace, name, reference)
}
func (Sources) DiscoverSkills(workspace string) (values.Skills, error) {
	inventory, err := guidance.DiscoverSkills(workspace)
	if err != nil {
		return values.Skills{}, err
	}
	result := values.Skills{Entries: make([]values.Skill, 0, len(inventory.Entries)), Refusals: inventory.Refusals}
	for _, skill := range inventory.Entries {
		result.Entries = append(result.Entries, values.Skill{Name: skill.Name, Description: skill.Description, Source: skill.Source})
	}
	return result, nil
}

type Memory struct{}

func (Memory) Inspect(workspace, id string) ([]memory.Record, error) {
	return projectmemory.Inspect(workspace, id)
}
func (Memory) Set(workspace string, record memory.Record, update bool) (memory.Record, error) {
	return projectmemory.Set(workspace, record, update)
}
func (Memory) Review(workspace, id string) (memory.Record, error) {
	return projectmemory.Review(workspace, id)
}
func (Memory) Forget(workspace, id string) error {
	_, err := projectmemory.Forget(workspace, id)
	return err
}

// inspectPreferences preserves read-only inspection and identity/trust checks.
func inspectPreferences(workspace, id string) (resources.RecordedPreferenceTask, error) {
	identity, err := os.Stat(workspace)
	if err != nil {
		return resources.RecordedPreferenceTask{}, errors.New("could not identify the workspace directory")
	}
	header, report, err := session.InspectPreferences(id, identity)
	if err != nil {
		return resources.RecordedPreferenceTask{}, err
	}
	if err := sessionruntime.VerifyWorkspace(header, workspace, identity); err != nil {
		return resources.RecordedPreferenceTask{}, err
	}
	return report, nil
}

// Dependencies is explicitly selected by the executable. No application facade
// constructs adapters and sessionruntime has no hidden resource defaults.
func Dependencies() resources.Dependencies {
	return resources.Dependencies{
		Workspace: guidance.Workspace, Sources: Sources{}, Skills: Sources{},
		EditPreferences: guidance.EditPreferences, History: inspectPreferences,
		Memory: Memory{}, CheckTimeout: broker.ProjectCheckTimeout,
	}
}
