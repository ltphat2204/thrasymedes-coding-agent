package app

import (
	values "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
)

type ResumeAction = core.ResumeAction
type ResumeRouting = core.ResumeRouting

const (
	ResumeConversation    = core.ResumeConversation
	ResumeAlignedTurn     = core.ResumeAlignedTurn
	ResumeWaiting         = core.ResumeWaiting
	ResumePlannedWorkflow = core.ResumePlannedWorkflow
)

var ErrInvalidPlanningDraft = core.ErrInvalidPlanningDraft

func ExplainWorkflow(workspace, id, taskID string, deps core.Dependencies) (values.WorkflowHistory, error) {
	return core.ExplainWorkflow(workspace, id, taskID, deps)
}
