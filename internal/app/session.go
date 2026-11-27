// Package app is the transitional application facade. Session lifecycle and
// turn orchestration live in usecase/session and are import-enforced there.
package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

type Config = core.Config

// Open adds explicit bridges for capabilities migrating in subsequent tickets.
// Dependencies are supplied by the caller, never constructed by this facade.
func Open(ctx context.Context, cfg Config) (*Session, error) {
	s := &Session{}
	cfg.Extensions = s.legacyExtensions()
	opened, err := core.Open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s.attach(opened)
	return s, nil
}
