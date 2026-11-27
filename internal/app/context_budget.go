package app

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

type ContextContributor = core.ContextContributor
type ContextExplanation = core.ContextExplanation

func LoadContextBudget(deps core.Dependencies, workspace string, header values.Header) (agent.ContextBudget, error) {
	return core.LoadContextBudget(deps, workspace, header)
}
func ExplainContext(deps core.Dependencies, inspection core.InspectionDependencies, id string) (ContextExplanation, error) {
	return ExplainWorkspaceContext(deps, inspection, "", id)
}
func ExplainWorkspaceContext(deps core.Dependencies, inspection core.InspectionDependencies, workspace, id string) (ContextExplanation, error) {
	return core.ExplainWorkspaceContext(deps, inspection, workspace, id)
}
