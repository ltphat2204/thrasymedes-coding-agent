package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

const CommitGate = core.CommitGate

var ErrNoCommitProposal = core.ErrNoCommitProposal

type CommitRequest = core.CommitRequest
type CommitOutcome = core.CommitOutcome

func CommitProposal(ctx context.Context, req CommitRequest, deps core.Dependencies) (Gate, error) {
	return core.CommitProposal(ctx, req, deps)
}
func CheckTicketCheckout(ctx context.Context, workspace string, deps core.Dependencies) error {
	return core.CheckTicketCheckout(ctx, workspace, deps)
}
func VerifyTicketCommit(ctx context.Context, workspace, source, review string, deps core.Dependencies) error {
	return core.VerifyTicketCommit(ctx, workspace, source, review, deps)
}
