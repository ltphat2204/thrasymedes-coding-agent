package broker

import (
	"context"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

func (b *Workspace) SetHooks(hooks agent.Hooks) { b.hooks = hooks }

func (b *Workspace) observeTool(call agent.Call, nested bool, emit agent.Emit) (agent.Emit, func(context.Context, agent.Message, error)) {
	event := agent.ToolObservation{Name: textsafe.Redact(call.Name, b.secrets...), Nested: nested}
	agent.Observe(b.hooks.BeforeTool, event)
	if b.hooks.AfterTool == nil {
		return emit, func(context.Context, agent.Message, error) {}
	}
	var decision agent.Decision
	observed := func(kind, parent string, data any) (string, error) {
		if kind == "approval.decided" {
			decision = data.(agent.ApprovalDecision).Decision
		}
		return emit(kind, parent, data)
	}
	return observed, func(ctx context.Context, message agent.Message, err error) {
		switch {
		case decision == agent.Cancelled || ctx.Err() != nil:
			event.Status = "cancelled"
		case decision == agent.Denied || decision == agent.Unavailable:
			event.Status = string(decision)
		case err != nil || message.Result == nil || message.Result.Error != "":
			event.Status = "failed"
		default:
			event.Status = "completed"
		}
		agent.Observe(b.hooks.AfterTool, event)
	}
}
