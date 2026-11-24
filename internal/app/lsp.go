package app

import (
	"context"

	"thrasymedes/internal/infrastructure/codeintel"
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
func QueryWorkspaceLSP(ctx context.Context, req WorkspaceRequest, query LSPRequest, beforeEnable func()) (LSPResult, error) {
	_, tools, _, err := inspectWorkspace(req, false)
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

// EnableLSP is invocation-local; it does not write an authorization to the session.
func (s *Session) EnableLSP() error { return s.tools.EnableTaskLSP() }
