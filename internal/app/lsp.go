package app

import (
	"context"

	values "thrasymedes/internal/domain/codeintel"
	"thrasymedes/internal/usecase/lsp"
)

type LSPRequest = values.Request
type LSPResult = values.Result
type LSPOperation = values.Operation
type LSPDependencies = lsp.Dependencies

const (
	LSPDefinition       = values.Definition
	LSPReferences       = values.References
	LSPHover            = values.Hover
	LSPDiagnostics      = values.Diagnostics
	LSPDocumentSymbols  = values.DocumentSymbols
	LSPWorkspaceSymbols = values.WorkspaceSymbols
)

// QueryWorkspaceLSP requires invocation-local opt-in and announces trust after
// validating the workspace, before enabling the external toolchain.
func QueryWorkspaceLSP(ctx context.Context, req WorkspaceRequest, query LSPRequest, enable bool, beforeEnable func(), d LSPDependencies) (LSPResult, error) {
	return lsp.Query(ctx, req, query, enable, beforeEnable, d)
}
