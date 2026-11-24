package broker

import (
	"context"

	"thrasymedes/internal/usecase/agent"
)

// Invoke owns the review, decision and durable tool trace around execution.
func (b *Workspace) Invoke(ctx context.Context, call agent.Call, modelResponseEventID string, approve agent.Approve, emit agent.Emit) (message agent.Message, blocked bool, err error) {
	emit, done := b.observeTool(call, false, emit)
	defer func() { done(ctx, message, err) }()
	if refusal := b.toolRefusal(call.Name, false); refusal != "" {
		return agent.ExecutePreparedAction(ctx, call, modelResponseEventID, approve, emit, agent.PreparedAction{}, agent.ToolResult{Error: refusal})
	}
	if call.Name == codeTool {
		return b.invokeCode(ctx, call, modelResponseEventID, approve, emit)
	}
	if b.mcp != nil && b.mcp.Handles(call.Name) {
		return b.mcp.Invoke(ctx, call, modelResponseEventID, approve, emit)
	}
	action, result := b.prepare(ctx, call, false)
	return agent.ExecutePreparedAction(ctx, call, modelResponseEventID, approve, emit, action, result)
}

// Review tools are default-deny, including calls not advertised to the model.
// The isolated Code Mode worker may compute, but cannot reach workspace tools.
func (b *Workspace) toolRefusal(name string, nested bool) string {
	if b.parentPolicy != nil {
		if name != readTool && !(name == editTool && len(b.writePaths) > 0) && !(name == codeTool && !nested && b.codeExecutable != "") {
			return "tool denied by delegated scope"
		}
		if refusal := b.parentPolicy.toolRefusal(name, nested); refusal != "" {
			return refusal
		}
	}
	if b.pinnedReview && (nested || name != codeTool) {
		return "tool denied: pinned review is read-only and uses only its recorded inputs"
	}
	if nested && name == directoryTool {
		return "tool denied in Code Mode"
	}
	if b.gitToolDenied(name) {
		return gitBoundaryRefusal
	}
	return ""
}

func (b *Workspace) prepare(ctx context.Context, call agent.Call, nested bool) (agent.PreparedAction, agent.ToolResult) {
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
			// Reading the in-memory journal has no external effect to start.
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
