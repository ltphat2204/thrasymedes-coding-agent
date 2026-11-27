package app

import (
	"context"
	"errors"
	"os"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/codeintel"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
)

type LSPRequest = codeintel.Request
type LSPResult = codeintel.Result
type LSPOperation = codeintel.Operation

const (
	LSPDefinition       = codeintel.Definition
	LSPReferences       = codeintel.References
	LSPHover            = codeintel.Hover
	LSPDiagnostics      = codeintel.Diagnostics
	LSPDocumentSymbols  = codeintel.DocumentSymbols
	LSPWorkspaceSymbols = codeintel.WorkspaceSymbols
)

// QueryWorkspaceLSP requires invocation-local developer opt-in. beforeEnable,
// when provided, announces the trust boundary after workspace validation and
// before enabling the toolchain.
func QueryWorkspaceLSP(ctx context.Context, req WorkspaceRequest, query LSPRequest, enable bool, beforeEnable func()) (LSPResult, error) {
	if !enable {
		return LSPResult{}, errors.New("LSP is disabled; pass --enable-lsp for this invocation")
	}
	tools, err := inspectLSPWorkspace(req)
	if err != nil {
		return LSPResult{}, err
	}
	defer tools.Close()
	if beforeEnable != nil {
		beforeEnable()
	}
	if err := tools.EnableLSP(); err != nil {
		return LSPResult{}, err
	}
	return tools.LSP(ctx, query)
}

// inspectLSPWorkspace is the explicit ticket 11 transition. Standalone LSP
// retains exact-directory validation; it is not used by migrated workspace APIs.
func inspectLSPWorkspace(req WorkspaceRequest) (*broker.Workspace, error) {
	path, err := sessionruntime.CanonicalExactWorkspace(req.Workspace)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, errors.New("could not identify the workspace directory")
	}
	if req.SessionID == "" {
		return broker.Open(path, "", req.OpenAIKey)
	}
	header, _, err := session.InspectWorkspace(req.SessionID, info)
	if err != nil {
		return nil, err
	}
	return broker.OpenForSession(path, "", header, req.OpenAIKey)
}

// EnableLSP is invocation-local; it does not write an authorization to the session.
func (s *Session) EnableLSP() error { return s.tools.EnableTaskLSP() }
