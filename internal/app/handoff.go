package app

import (
	values "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
)

type Handoff = values.Handoff

const HandoffCheckLimit = core.HandoffCheckLimit

func ShowHandoff(deps core.InspectionDependencies, id string) (Handoff, error) {
	return core.ShowHandoff(deps, id)
}
func SaveHandoff(deps core.Dependencies, source, decisions, next string, checks []string, key string) (string, error) {
	return SaveWorkspaceHandoff(deps, "", source, decisions, next, checks, key)
}
func SaveWorkspaceHandoff(deps core.Dependencies, workspace, source, decisions, next string, checks []string, key string) (string, error) {
	return core.SaveWorkspaceHandoff(deps, workspace, source, decisions, next, checks, key)
}
