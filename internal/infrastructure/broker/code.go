package broker

import (
	"context"
	"encoding/json"
	"errors"
	"thrasymedes/internal/infrastructure/codemode"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/toolbroker"
)

const (
	codeTool     = "code"
	checkLogTool = "read_check_log"
)

func (b *Workspace) SetSessionLog(log *session.Log) { b.log = log }

// VerifyCodeMode exercises the actual process/isolation boundary before source.
func (b *Workspace) VerifyCodeMode(ctx context.Context, executable string) error {
	b.scope.CodeEnabled = false
	b.codeExecutable = ""
	if err := codemode.Verify(ctx, executable); err != nil {
		return err
	}
	b.codeExecutable, b.scope.CodeEnabled = executable, true
	return nil
}
func codeDefinition() agent.Tool {
	return agent.Tool{Name: codeTool, Description: "Run a synchronous JavaScript function body. Do not use await, async, or promises. Supply source (max 32 KiB) or a same-session script_id and set the other field to an empty string. Use tools.read({path}), tools.edit({path,content}), tools.readCheckLog({run_id}), text(value), and return a summary. Each edit requires separate approval. No shell, Git operations or nested checks. Limits: 25 nested calls, 60 seconds, 8 KiB result.", Schema: map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"source", "script_id"}, "properties": map[string]any{"source": map[string]any{"type": "string"}, "script_id": map[string]any{"type": "string"}},
	}}
}

// codeWorker maps only process/protocol outcomes, never application receipts.
type codeWorker struct{ workspace *Workspace }

func (w codeWorker) Execute(ctx context.Context, source, trace string, invoke func(context.Context, string, json.RawMessage) (json.RawMessage, error)) (toolbroker.WorkerResult, error) {
	result, err := codemode.Execute(ctx, w.workspace.codeExecutable, source, trace, invoke)
	var isolation *codemode.IsolationError
	var rejected *codemode.RejectedCall
	switch {
	case errors.As(err, &isolation):
		err = &toolbroker.IsolationError{Err: err}
	case errors.As(err, &rejected):
		err = &toolbroker.RejectedCall{Name: rejected.Name, Args: rejected.Args, Err: err}
	}
	return toolbroker.WorkerResult{Summary: result.Summary, Truncated: result.Truncated}, err
}

type codeJournal struct{ log *session.Log }

func (j codeJournal) SavedScript(id string) (string, bool) { return j.log.SavedScript(id) }
func (j codeJournal) CodeCalls(id string) ([]toolbroker.CodeCall, error) {
	trace, err := j.log.CodeTrace(id)
	calls := make([]toolbroker.CodeCall, len(trace.Calls))
	for i, c := range trace.Calls {
		calls[i] = toolbroker.CodeCall{Number: c.Number, Name: c.Call.Name, Outcome: c.Outcome, Approval: c.Approval}
	}
	return calls, err
}
func (j codeJournal) CompletedCheckLog(id string) (agent.ToolResult, error) {
	return j.log.CompletedCheckLog(id)
}
