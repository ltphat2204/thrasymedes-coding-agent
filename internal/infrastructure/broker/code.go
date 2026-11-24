package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/codemode"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

const (
	codeTool     = "code"
	checkLogTool = "read_check_log"
)

var errNestedApproval = errors.New(agent.ApprovalUnavailable)

func (b *Workspace) SetSessionLog(log *session.Log) { b.log = log }

// VerifyCodeMode enables the tool only after exercising the worker boundary.
func (b *Workspace) VerifyCodeMode(ctx context.Context, executable string) error {
	b.codeExecutable = ""
	if err := codemode.Verify(ctx, executable); err != nil {
		return err
	}
	b.codeExecutable = executable
	return nil
}

func codeDefinition() agent.Tool {
	return agent.Tool{
		Name:        codeTool,
		Description: "Run a synchronous JavaScript function body. Do not use await, async, or promises. Supply source (max 32 KiB) or a same-session script_id and set the other field to an empty string. Use tools.read({path}), tools.edit({path,content}), tools.readCheckLog({run_id}), text(value), and return a summary. Each edit requires separate approval. No shell, Git operations or nested checks. Limits: 25 nested calls, 60 seconds, 8 KiB result.",
		Schema: map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"source", "script_id"},
			"properties": map[string]any{"source": map[string]any{"type": "string"}, "script_id": map[string]any{"type": "string"}},
		},
	}
}

func codeArgs(args string) (source, scriptID string, err error) {
	if fields, err := stringArgs(args, "source", "script_id"); err == nil && (fields["source"] == "") != (fields["script_id"] == "") {
		return fields["source"], fields["script_id"], nil
	}
	if fields, err := stringArgs(args, "source"); err == nil && fields["source"] != "" {
		return fields["source"], "", nil
	}
	if fields, err := stringArgs(args, "script_id"); err == nil && fields["script_id"] != "" {
		return "", fields["script_id"], nil
	}
	return "", "", errors.New("code requires exactly one non-empty source or script_id")
}

func (b *Workspace) invokeCode(ctx context.Context, call agent.Call, parent string, approve agent.Approve, emit agent.Emit) (agent.Message, bool, error) {
	finish := func(result agent.ToolResult) (agent.Message, bool, error) {
		return agent.ExecutePreparedAction(ctx, call, parent, approve, emit, agent.PreparedAction{}, result)
	}
	if b.codeExecutable == "" || b.log == nil {
		return finish(agent.ToolResult{Error: "Code Mode unavailable: macOS worker isolation could not be verified"})
	}
	source, scriptID, err := codeArgs(call.Arguments)
	if err != nil {
		return finish(agent.ToolResult{Error: err.Error()})
	}
	newSource := scriptID == ""
	if !newSource {
		var ok bool
		source, ok = b.log.SavedScript(scriptID)
		if !ok {
			return finish(agent.ToolResult{Error: "saved script not found in this session"})
		}
	}
	if len(source) > codemode.MaxSourceBytes || textsafe.ContainsSecret(source, b.secrets...) {
		return finish(agent.ToolResult{Error: "script exceeds the source limit or contains private credential data"})
	}
	if ctx.Err() != nil {
		return finish(agent.ToolResult{Error: "turn stopped before Code Mode started"})
	}
	parent, err = emit("tool.started", parent, call)
	if err != nil {
		return agent.Message{}, false, err
	}
	if newSource {
		scriptID, err = emit("code.saved", parent, source)
		if err != nil {
			return agent.Message{}, false, err
		}
	}
	traceID, err := emit("code.run", parent, scriptID)
	if err != nil {
		return agent.Message{}, false, err
	}
	result, err := b.runCode(ctx, source, traceID, scriptID, approve, emit)
	if err != nil {
		return agent.Message{}, false, err
	}
	message, _, err := finish(result)
	return message, result.Code.Status == "approval_required", err
}

func (b *Workspace) runCode(ctx context.Context, source, traceID, scriptID string, approve agent.Approve, emit agent.Emit) (agent.ToolResult, error) {
	var calls int
	var traceErr error
	summary, runErr := codemode.Execute(ctx, b.codeExecutable, source, traceID, func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !b.takeNestedCall() {
			return nil, errors.New("delegated tool call limit reached")
		}
		calls++
		result, err := b.nestedCall(ctx, traceID, calls, name, args, approve, emit, "")
		if err != nil {
			if !errors.Is(err, errNestedApproval) {
				traceErr = err
			}
			return nil, err
		}
		return json.Marshal(result)
	})
	if traceErr != nil {
		return agent.ToolResult{}, traceErr
	}
	var rejected *codemode.RejectedCall
	if errors.As(runErr, &rejected) && b.takeNestedCall() {
		if _, err := b.nestedCall(ctx, traceID, calls+1, rejected.Name, rejected.Args, nil, emit, runErr.Error()); err != nil {
			return agent.ToolResult{}, err
		}
	}
	trace, err := b.log.CodeTrace(traceID)
	if err != nil {
		return agent.ToolResult{}, err
	}
	receipt := &agent.CodeResult{TraceID: traceID, ScriptID: scriptID, Status: "completed"}
	result := agent.ToolResult{Code: receipt, Content: textsafe.Redact(summary.Summary, b.secrets...), Truncated: summary.Truncated}
	var isolationErr *codemode.IsolationError
	switch {
	case errors.As(runErr, &isolationErr):
		b.codeExecutable = ""
		receipt.Status = "unavailable"
		result.Error = textsafe.Redact(isolationErr.Error(), b.secrets...)
	case errors.Is(runErr, context.DeadlineExceeded):
		receipt.Status = "timed_out"
		result.Error = "Code Mode time limit reached; edits were not rolled back"
	case errors.Is(runErr, context.Canceled):
		receipt.Status = "cancelled"
		result.Error = "Code Mode cancelled; edits were not rolled back"
	case errors.Is(runErr, errNestedApproval):
		receipt.Status = "approval_required"
		result.Error = errNestedApproval.Error()
	case runErr != nil:
		receipt.Status = "failed"
		result.Error = textsafe.Redact(runErr.Error(), b.secrets...)
	}
	for _, call := range trace.Calls {
		switch {
		case call.Outcome == "unknown":
			receipt.UnknownCalls = append(receipt.UnknownCalls, call.Number)
		case call.Outcome == "completed" && call.Call.Name == editTool && call.Approval == agent.Approved:
			receipt.CompletedEdits = append(receipt.CompletedEdits, call.Number)
		}
	}
	result.BoundCodeResult()
	_, err = emit("code.finished", traceID, result)
	return result, err
}

func (b *Workspace) takeNestedCall() bool {
	if b.childBudget == nil {
		return true
	}
	if *b.childBudget <= 0 {
		return false
	}
	*b.childBudget--
	return true
}

func (b *Workspace) nestedCall(ctx context.Context, traceID string, number int, name string, args json.RawMessage, approve agent.Approve, emit agent.Emit, refusal string) (result agent.ToolResult, err error) {
	call := agent.Call{ID: fmt.Sprintf("nested-%d", number), Name: name, Arguments: string(args)}
	var action agent.PreparedAction
	toolEmit, done := b.observeTool(call, true, func(kind, parent string, data any) (string, error) {
		return emit("code."+kind, parent, data)
	})
	var observed agent.Message
	defer func() { done(ctx, observed, err) }()
	switch {
	case textsafe.ContainsSecret(name, b.secrets...) || b.privateArguments(call.Arguments):
		call.Name, call.Arguments = "[redacted]", "{}"
		result.Error = "nested request contains private credential data"
	case b.toolRefusal(name, true) != "":
		result.Error = b.toolRefusal(name, true)
	case refusal != "":
		result.Error = refusal
	case name == readTool || name == editTool:
		action, result = b.prepare(ctx, call, true)
	case name == checkLogTool:
		action.Run = func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error) {
			fields, err := stringArgs(call.Arguments, "run_id")
			if err != nil {
				return agent.ToolResult{Error: "read_check_log requires a run_id"}, nil
			}
			log, err := b.log.CompletedCheckLog(fields["run_id"])
			if err != nil {
				return agent.ToolResult{Error: err.Error()}, nil
			}
			if _, err := start(); err != nil {
				return agent.ToolResult{}, err
			}
			var capped bool
			log.Content, capped = textsafe.CapUTF8(textsafe.Redact(log.Content, b.secrets...), session.CheckOutputLimit)
			log.Truncated = log.Truncated || capped
			return log, nil
		}
	default:
		result.Error = "tool denied in Code Mode"
	}
	parent, err := emit("code.call", traceID, call)
	if err != nil {
		return agent.ToolResult{}, err
	}
	message, blocked, err := agent.ExecutePreparedAction(ctx, call, parent, approve, toolEmit, action, result)
	observed = message
	if err != nil {
		return agent.ToolResult{}, err
	}
	if blocked {
		return *message.Result, errNestedApproval
	}
	return *message.Result, nil
}

func (b *Workspace) privateArguments(args string) bool {
	if len(b.secrets) == 0 {
		return false
	}
	if textsafe.ContainsSecret(args, b.secrets...) {
		return true
	}
	secret, malformed := textsafe.InspectEscapedJSON(args, func(s string) bool { return textsafe.ContainsSecret(s, b.secrets...) })
	return secret || malformed
}
