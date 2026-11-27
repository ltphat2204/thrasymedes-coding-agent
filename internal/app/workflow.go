package app

import core "thrasymedes/internal/usecase/session"

type ResumeAction = core.ResumeAction
type ResumeRouting = core.ResumeRouting

const (
	ResumeConversation    = core.ResumeConversation
	ResumeAlignedTurn     = core.ResumeAlignedTurn
	ResumeWaiting         = core.ResumeWaiting
	ResumePlannedWorkflow = core.ResumePlannedWorkflow
)

var ErrInvalidPlanningDraft = core.ErrInvalidPlanningDraft
var ExplainWorkflow = core.ExplainWorkflow
