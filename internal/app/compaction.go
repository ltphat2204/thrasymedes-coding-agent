package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

type CompactionResult = core.CompactionResult
type CompactionRequest = core.CompactionRequest

var ErrCompactionCanceled = core.ErrCompactionCanceled

func CompactSession(ctx context.Context, req CompactionRequest) (CompactionResult, error) {
	return core.CompactSession(ctx, req)
}
