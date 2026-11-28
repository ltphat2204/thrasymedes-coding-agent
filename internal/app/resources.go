package app

import (
	"thrasymedes/internal/domain/guidance"
	"thrasymedes/internal/usecase/resources"
)

// Resource contracts are inward values; callers supply concrete dependencies at
// composition, never through implicit filesystem or credential defaults.
type ResourceDependencies = resources.Dependencies
type ResourceReport = resources.ResourceReport
type Instructions = guidance.Instructions
type Skills = guidance.Skills
type PreferenceFilters = resources.PreferenceFilters
type PreferenceSnapshot = guidance.PreferenceSnapshot

func ExplainResources(d ResourceDependencies, start string) (ResourceReport, error) {
	return resources.ExplainResources(d, start)
}
func ReadSkill(d ResourceDependencies, start, name, reference string) (string, error) {
	return resources.ReadSkill(d, start, name, reference)
}
func ExplainPreferences(d ResourceDependencies, start string, filters PreferenceFilters) (PreferenceSnapshot, error) {
	return resources.ExplainPreferences(d, start, filters)
}
func EditPreferences(d ResourceDependencies, start, layer, path string) error {
	return resources.EditPreferences(d, start, layer, path)
}
