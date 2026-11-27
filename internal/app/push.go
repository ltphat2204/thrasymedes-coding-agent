package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

const PushGate = core.PushGate

type CommitReceiptLookup = core.CommitReceiptLookup
type PushRequest = core.PushRequest

func PushProposal(ctx context.Context, req PushRequest, deps core.Dependencies) (Gate, error) {
	return core.PushProposal(ctx, req, deps)
}
