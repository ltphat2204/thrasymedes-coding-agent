package broker

import (
	"context"
	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/toolbroker"
)

func (b *Workspace) policy() *toolbroker.Broker {
	p := &toolbroker.Broker{Scope: &b.scope, Effects: b, Worker: codeWorker{b}, Secrets: b.secrets, Hooks: b.hooks}
	if b.log != nil {
		p.Journal = codeJournal{b.log}
	}
	return p
}
func (b *Workspace) Invoke(ctx context.Context, call agent.Call, parent string, approve agent.Approve, emit agent.Emit) (agent.Message, bool, error) {
	return b.policy().Invoke(ctx, call, parent, approve, emit)
}
func (b *Workspace) toolRefusal(name string, nested bool) string {
	return b.scope.Refusal(name, nested, b.gitToolDenied(name))
}
func (b *Workspace) SetHooks(hooks agent.Hooks) { b.hooks = hooks }

// SetAutoWrite is an invocation grant, not a journal-derived preference.
func (b *Workspace) SetAutoWrite(enabled bool) { b.scope.AutoWrite = enabled }

// Prepare validates and binds concrete effects, not their authorization/order.
func (b *Workspace) Prepare(ctx context.Context, call agent.Call, nested bool, parent string, emit agent.Emit) (agent.PreparedAction, agent.ToolResult) {
	if b.mcp != nil && b.mcp.Handles(call.Name) {
		return b.mcp.prepare(call, func(server string) error {
			_, err := emit("mcp.connection.started", parent, struct {
				CallID string `json:"call_id"`
				Server string `json:"server"`
			}{call.ID, textsafe.Redact(server, b.secrets...)})
			return err
		})
	}
	switch call.Name {
	case readTool, directoryTool:
		return agent.PreparedAction{Run: func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error) {
			if _, err := start(); err != nil {
				return agent.ToolResult{}, err
			}
			if call.Name == directoryTool {
				return b.listDirectory(ctx, call.Arguments), nil
			}
			return b.read(call.Arguments, b.toolRefusal(directoryTool, nested) == ""), nil
		}}, agent.ToolResult{}
	case evidenceTool:
		if b.log != nil {
			return agent.PreparedAction{}, b.readEvidence(call.Arguments)
		}
		return agent.PreparedAction{}, agent.ToolResult{Error: "historical evidence is unavailable without a session"}
	case editTool:
		if ctx.Err() != nil {
			return agent.PreparedAction{}, agent.ToolResult{Error: "turn stopped before edit review"}
		}
		return b.prepareEdit(call.Arguments)
	case checkTool:
		return b.prepareCheck(call.Arguments)
	case docsTool, "docs.fetch":
		return b.prepareDocs(call.Arguments)
	case lspDefinition, lspReferences, lspHover, lspDocumentSymbols, lspWorkspaceSymbols, lspDiagnostics:
		return b.prepareLSP(call)
	default:
		return agent.PreparedAction{}, agent.ToolResult{Error: "unknown tool"}
	}
}
