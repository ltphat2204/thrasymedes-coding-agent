// Package lsp owns invocation-local standalone inspection. Agent tool dispatch
// remains separate and uses the shared prepared-action policy.
package lsp

import (
	"context"
	"errors"

	values "thrasymedes/internal/domain/codeintel"
	sessionvalues "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
	"thrasymedes/internal/usecase/workspace"
)

// Client exposes only read-only queries and invocation-local lifecycle, never
// task-tool dispatch or Code Mode capabilities.
type Client interface {
	Close() error
	EnableLSP() error
	LSP(context.Context, values.Request) (values.Result, error)
}

type Dependencies struct {
	ExactWorkspace func(string) (string, error)
	Identify       func(string) (core.WorkspaceIdentity, error)
	InspectSession func(string, core.WorkspaceIdentity) (sessionvalues.Header, error)
	Open           func(string, *sessionvalues.Header, ...string) (Client, error)
}

// Query validates the exact selected directory before announcing trust, then
// enables and queries only for this invocation. Close also runs on failures.
func Query(ctx context.Context, req workspace.Request, query values.Request, enable bool, beforeEnable func(), d Dependencies) (values.Result, error) {
	if !enable {
		return values.Result{}, errors.New("LSP is disabled; pass --enable-lsp for this invocation")
	}
	if err := ctx.Err(); err != nil {
		return values.Result{}, err
	}
	if d.ExactWorkspace == nil || d.Identify == nil || d.Open == nil {
		return values.Result{}, errors.New("LSP dependencies are required")
	}
	path, err := d.ExactWorkspace(req.Workspace)
	if err != nil {
		return values.Result{}, err
	}
	identity, err := d.Identify(path)
	if err != nil {
		return values.Result{}, err
	}
	var header *sessionvalues.Header
	if req.SessionID != "" {
		if d.InspectSession == nil {
			return values.Result{}, errors.New("LSP session inspection is required")
		}
		h, err := d.InspectSession(req.SessionID, identity)
		if err != nil {
			return values.Result{}, err
		}
		header = &h
	}
	client, err := d.Open(path, header, req.OpenAIKey)
	if err != nil {
		return values.Result{}, err
	}
	defer client.Close()
	if err := ctx.Err(); err != nil {
		return values.Result{}, err
	}
	if beforeEnable != nil {
		beforeEnable()
	}
	if err := ctx.Err(); err != nil {
		return values.Result{}, err
	}
	if err := client.EnableLSP(); err != nil {
		return values.Result{}, err
	}
	return client.LSP(ctx, query)
}
