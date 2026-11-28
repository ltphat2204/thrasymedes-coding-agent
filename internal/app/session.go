// Package app retains compatibility names for inward application capabilities.
// All lifecycle and orchestration belongs to usecase/session.
package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

type Config = core.Config
type Session = core.Session

func Open(ctx context.Context, cfg Config) (*Session, error) { return core.Open(ctx, cfg) }
