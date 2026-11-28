package session

import "thrasymedes/internal/usecase/agent"

type CodeTrace struct {
	TraceID  string            `json:"trace_id"`
	ScriptID string            `json:"script_id"`
	Source   string            `json:"source"`
	Status   string            `json:"status"`
	Calls    []CodeCall        `json:"calls"`
	Result   *agent.ToolResult `json:"result,omitempty"`
}

type CodeCall struct {
	Number   int               `json:"number"`
	Call     agent.Call        `json:"call"`
	Approval agent.Decision    `json:"approval,omitempty"`
	Outcome  string            `json:"outcome"`
	Result   *agent.ToolResult `json:"result,omitempty"`
}
