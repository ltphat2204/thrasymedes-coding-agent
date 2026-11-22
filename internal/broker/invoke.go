package broker

import (
	"context"

	"thrasymedes/internal/agent"
)

const approvalUnavailable = "approval requires interactive input and a prompt on the same terminal"

type approvalDecision struct {
	Decision agent.Decision `json:"decision"`
}

// Prepared actions never leave the broker. run must record start before any
// effect, and may refuse without recording a start.
type action struct {
	title   string
	review  string
	warning string
	lock    func(context.Context) (func(), error)
	paused  bool
	run     func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error)
}

// Invoke owns the review, decision and durable tool trace around execution.
func (b *Workspace) Invoke(ctx context.Context, call agent.Call, modelResponseEventID string, approve agent.Approve, emit agent.Emit) (message agent.Message, blocked bool, err error) {
	emit, done := b.observeTool(call, false, emit)
	defer func() { done(ctx, message, err) }()
	if refusal := b.toolRefusal(call.Name, false); refusal != "" {
		return execute(ctx, call, modelResponseEventID, approve, emit, action{}, agent.ToolResult{Error: refusal})
	}
	if call.Name == codeTool {
		return b.invokeCode(ctx, call, modelResponseEventID, approve, emit)
	}
	if b.mcp != nil && b.mcp.Handles(call.Name) {
		return b.mcp.Invoke(ctx, call, modelResponseEventID, approve, emit)
	}
	action, result := b.prepare(ctx, call, false)
	return execute(ctx, call, modelResponseEventID, approve, emit, action, result)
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

func execute(ctx context.Context, call agent.Call, parent string, approve agent.Approve, emit agent.Emit, action action, result agent.ToolResult) (agent.Message, bool, error) {
	blocked := action.paused
	if action.review != "" {
		requestID, err := emit("approval.requested", parent, agent.ApprovalRequest{Call: call, Title: action.title})
		if err != nil {
			return agent.Message{}, false, err
		}
		decision := agent.Unavailable
		if approve != nil && ctx.Err() == nil {
			review := action.review
			if action.warning != "" {
				review += "\n" + action.warning
			}
			decision = approve(ctx, review)
		}
		if ctx.Err() != nil {
			decision = agent.Cancelled
		}
		parent, err = emit("approval.decided", requestID, approvalDecision{decision})
		if err != nil {
			return agent.Message{}, false, err
		}
		switch decision {
		case agent.Approved:
		case agent.Denied:
			action.run = nil
			result.Error = "action denied"
		case agent.Cancelled:
			action.run = nil
			result.Error = "action cancelled before approval"
		default:
			action.run = nil
			result.Error = approvalUnavailable
			blocked = true
		}
	}
	if action.run != nil {
		if ctx.Err() != nil {
			result.Error = "turn stopped before the tool started"
		} else {
			if action.lock != nil {
				unlock, err := action.lock(ctx)
				if err != nil {
					result.Error = err.Error()
				} else {
					defer unlock()
				}
			}
			if result.Error == "" {
				var err error
				result, err = action.run(ctx, func() (string, error) {
					id, err := emit("tool.started", parent, call)
					if err == nil {
						parent = id
					}
					return id, err
				})
				if err != nil {
					return agent.Message{}, false, err
				}
			}
		}
	}
	if result.Check != nil && call.Name == checkTool {
		result.Check.RunID = parent
	}
	message := agent.Message{Role: "tool", CallID: call.ID, Result: &result}
	_, err := emit("tool.completed", parent, message)
	return message, blocked, err
}

func (b *Workspace) prepare(ctx context.Context, call agent.Call, nested bool) (action, agent.ToolResult) {
	switch call.Name {
	case readTool, directoryTool:
		return action{run: func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error) {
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
			return action{}, b.readEvidence(call.Arguments)
		}
		return action{}, agent.ToolResult{Error: "historical evidence is unavailable without a session"}
	case editTool:
		if ctx.Err() != nil {
			return action{}, agent.ToolResult{Error: "turn stopped before edit review"}
		}
		return b.prepareEdit(call.Arguments)
	case checkTool:
		return b.prepareCheck(call.Arguments)
	case docsTool, "docs.fetch":
		return b.prepareDocs(call.Arguments)
	case lspDefinition, lspReferences, lspHover, lspDocumentSymbols, lspWorkspaceSymbols, lspDiagnostics:
		return b.prepareLSP(call)
	default:
		return action{}, agent.ToolResult{Error: "unknown tool"}
	}
}
