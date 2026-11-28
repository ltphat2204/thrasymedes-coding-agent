package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

type TicketWorkflowOptions = core.TicketWorkflowOptions
type StartTicketWorkflowRequest = core.StartTicketWorkflowRequest
type ResumeTicketWorkflowRequest = core.ResumeTicketWorkflowRequest
type TicketWorkflowStage = core.TicketWorkflowStage
type TicketWorkflowEvent = core.TicketWorkflowEvent
type TicketWorkflowTurn = core.TicketWorkflowTurn
type TicketWorkflowWaitReason = core.TicketWorkflowWaitReason
type TicketWorkflowResult = core.TicketWorkflowResult
type TicketQAAction = core.TicketQAAction

const (
	TicketWorkflowStarted = core.TicketWorkflowStarted
	TicketAccepted        = core.TicketAccepted
	TicketImplementing    = core.TicketImplementing
	TicketTurnFinished    = core.TicketTurnFinished
	TicketQARejected      = core.TicketQARejected
	TicketCommitApproved  = core.TicketCommitApproved
)

func StartTicketWorkflow(ctx context.Context, req StartTicketWorkflowRequest, opts TicketWorkflowOptions) (TicketWorkflowResult, error) {
	return core.StartTicketWorkflow(ctx, req, opts)
}
func ResumeTicketWorkflow(ctx context.Context, req ResumeTicketWorkflowRequest, opts TicketWorkflowOptions) (TicketWorkflowResult, error) {
	return core.ResumeTicketWorkflow(ctx, req, opts)
}
