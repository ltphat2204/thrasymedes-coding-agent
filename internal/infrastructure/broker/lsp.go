package broker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/codeintel"
	"thrasymedes/internal/usecase/agent"
)

const (
	lspDefinition       = "lsp_definition"
	lspReferences       = "lsp_references"
	lspHover            = "lsp_hover"
	lspDocumentSymbols  = "lsp_document_symbols"
	lspWorkspaceSymbols = "lsp_workspace_symbols"
	lspDiagnostics      = "lsp_diagnostics"
)

var lspOperations = []struct {
	name        string
	operation   codeintel.Operation
	description string
}{
	{lspDefinition, codeintel.Definition, "Find TypeScript/JavaScript definitions"},
	{lspReferences, codeintel.References, "Find TypeScript/JavaScript references including declarations"},
	{lspHover, codeintel.Hover, "Inspect TypeScript/JavaScript type information and documentation"},
	{lspDocumentSymbols, codeintel.DocumentSymbols, "List symbols in a TypeScript/JavaScript file"},
	{lspWorkspaceSymbols, codeintel.WorkspaceSymbols, "Search for TypeScript/JavaScript symbols across the workspace"},
	{lspDiagnostics, codeintel.Diagnostics, "Report current TypeScript/JavaScript diagnostics for a file"},
}

var errLSPDisabled = errors.New("TypeScript LSP is not enabled for this invocation; use --enable-lsp")

// EnableTaskLSP enables model-requested LSP, not the standalone developer command.
func (b *Workspace) EnableTaskLSP() error {
	if b.gitToolDenied(lspDefinition) {
		return errors.New(gitBoundaryRefusal)
	}
	return b.EnableLSP()
}

// EnableLSP must be called only after explicit invocation-local developer
// opt-in. It resolves the installed server without starting it.
func (b *Workspace) EnableLSP() error {
	if !b.workspaceStillSelected() {
		return errors.New("TypeScript LSP workspace moved or changed identity")
	}
	if b.lsp != nil {
		return nil
	}
	client, err := codeintel.Open(b.workspace.Name(), b.secrets...)
	if err == nil {
		b.lsp = client
	}
	return err
}

func (b *Workspace) LSP(ctx context.Context, req codeintel.Request) (codeintel.Result, error) {
	if b.lsp == nil {
		return codeintel.Result{}, errLSPDisabled
	}
	if !b.workspaceStillSelected() {
		return codeintel.Result{}, errors.New("TypeScript LSP workspace moved or changed identity")
	}
	if req.Operation != codeintel.WorkspaceSymbols {
		parent, name, err := b.checkedParent(req.Path)
		if err != nil {
			return codeintel.Result{}, err
		}
		defer parent.Close()
		f, _, err := openRegular(parent, name)
		if err != nil {
			return codeintel.Result{}, err
		}
		f.Close()
	}
	b.lsp.ProtectSecrets(b.secrets...)
	return b.lsp.Query(ctx, req)
}

func lspFields(op codeintel.Operation) []string {
	switch op {
	case codeintel.Definition, codeintel.References, codeintel.Hover:
		return []string{"path", "line", "character"}
	case codeintel.WorkspaceSymbols:
		return []string{"query"}
	default:
		return []string{"path"}
	}
}

func lspTools() []agent.Tool {
	var tools []agent.Tool
	for _, op := range lspOperations {
		properties := map[string]any{}
		fields := lspFields(op.operation)
		for _, field := range fields {
			if field == "line" || field == "character" {
				properties[field] = map[string]any{"type": "integer", "minimum": 0}
			} else {
				properties[field] = map[string]any{"type": "string"}
			}
		}
		description := op.description + ". Results use workspace-relative paths and zero-based UTF-16 coordinates. Read-only."
		tools = append(tools, agent.Tool{Name: op.name, Description: description, Schema: map[string]any{
			"type": "object", "required": fields, "properties": properties, "additionalProperties": false,
		}})
	}
	return tools
}

func (b *Workspace) prepareLSP(call agent.Call) (agent.PreparedAction, agent.ToolResult) {
	if b.lsp == nil {
		return agent.PreparedAction{}, agent.ToolResult{Error: errLSPDisabled.Error()}
	}
	if b.policy().PrivateArguments(call.Arguments) {
		return agent.PreparedAction{}, agent.ToolResult{Error: "TypeScript LSP arguments contain private credential data or invalid JSON"}
	}
	var op codeintel.Operation
	for _, known := range lspOperations {
		if known.name == call.Name {
			op = known.operation
			break
		}
	}
	req, err := lspArgs(op, call.Arguments)
	if err != nil {
		return agent.PreparedAction{}, agent.ToolResult{Error: err.Error()}
	}
	return agent.PreparedAction{Run: func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error) {
		if _, err := start(); err != nil {
			return agent.ToolResult{}, err
		}
		result, err := b.LSP(ctx, req)
		if err != nil {
			return agent.ToolResult{Error: err.Error()}, nil
		}
		content, err := json.Marshal(result)
		if err != nil {
			return agent.ToolResult{Error: "could not encode TypeScript LSP result"}, nil
		}
		if textsafe.ContainsSecret(string(content), b.secrets...) {
			return agent.ToolResult{Error: "TypeScript LSP result contains private credential data"}, nil
		}
		return agent.ToolResult{Content: string(content), Truncated: result.Truncated}, nil
	}}, agent.ToolResult{}
}

func lspArgs(op codeintel.Operation, args string) (codeintel.Request, error) {
	req := codeintel.Request{Operation: op}
	fields := lspFields(op)
	invalid := errors.New("invalid TypeScript LSP arguments: expected " + strings.Join(fields, ", "))
	if len(args) > 8192 || !utf8.ValidString(args) {
		return req, invalid
	}
	if len(fields) == 1 {
		values, err := stringArgs(args, fields...)
		if err != nil {
			return req, invalid
		}
		req.Path, req.Query = values["path"], values["query"]
		return req, nil
	}
	d := json.NewDecoder(strings.NewReader(args))
	d.UseNumber()
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return req, invalid
	}
	seen := map[string]bool{}
	for range fields {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[name] {
			return req, invalid
		}
		seen[name] = true
		value, err := d.Token()
		if err != nil {
			return req, invalid
		}
		switch name {
		case "path":
			p, ok := value.(string)
			if !ok || strings.ContainsRune(p, utf8.RuneError) {
				return req, invalid
			}
			req.Path = p
		case "line", "character":
			n, ok := value.(json.Number)
			if !ok {
				return req, invalid
			}
			i, err := n.Int64()
			if err != nil || i < 0 || i > 512<<10 {
				return req, invalid
			}
			if name == "line" {
				req.Line = int(i)
			} else {
				req.Character = int(i)
			}
		default:
			return req, invalid
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return req, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return req, invalid
	}
	return req, nil
}
