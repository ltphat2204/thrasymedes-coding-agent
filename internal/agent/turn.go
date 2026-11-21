// Package agent owns the model/tool round trip. The provider never executes tools.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	maxModels = 6
	maxTools  = 12
	turnTime  = 2 * time.Minute
)

type Call struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Tool struct {
	Name, Description string
	Schema            map[string]any
	NonStrict         bool // Broker validates tools whose schemas cannot use provider strict mode.
}

type ToolResult struct {
	Content   string        `json:"content,omitempty"`
	Truncated bool          `json:"truncated,omitempty"`
	Error     string        `json:"error,omitempty"`
	Check     *CheckResult  `json:"check,omitempty"`
	Code      *CodeResult   `json:"code,omitempty"`
	Evidence  *EvidencePage `json:"evidence,omitempty"`
}

// EvidencePage locates Content in a retained, model-safe evidence document.
type EvidencePage struct {
	Reference  string `json:"reference"`
	Kind       string `json:"kind"`
	Offset     int    `json:"offset"`
	NextOffset *int   `json:"next_offset,omitempty"`
}

type CodeResult struct {
	TraceID        string `json:"trace_id"`
	ScriptID       string `json:"script_id"`
	Status         string `json:"status"`
	CompletedEdits []int  `json:"completed_edits,omitempty"`
	UnknownCalls   []int  `json:"unknown_calls,omitempty"`
}

type CheckResult struct {
	RunID    string `json:"run_id,omitempty"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Signal   string `json:"signal,omitempty"`
}

// Item order matters for provider continuation. Only the originating adapter
// interprets Continuation, which may contain opaque encrypted provider state.
type Item struct {
	Text         string          `json:"text,omitempty"`
	Refusal      string          `json:"refusal,omitempty"`
	Call         *Call           `json:"call,omitempty"`
	Continuation json.RawMessage `json:"continuation,omitempty"`
}

type Message struct {
	Role   string      `json:"role"`
	Text   string      `json:"text,omitempty"`
	Items  []Item      `json:"items,omitempty"`
	CallID string      `json:"call_id,omitempty"`
	Result *ToolResult `json:"result,omitempty"`
}

// Nil fields mean the provider did not report that measure, not zero.
type Usage struct {
	InputTokens      *int64 `json:"input_tokens,omitempty"`
	OutputTokens     *int64 `json:"output_tokens,omitempty"`
	TotalTokens      *int64 `json:"total_tokens,omitempty"`
	CachedTokens     *int64 `json:"cached_tokens,omitempty"`
	CacheWriteTokens *int64 `json:"cache_write_tokens,omitempty"`
	ReasoningTokens  *int64 `json:"reasoning_tokens,omitempty"`
}

// Quota is independent of token usage and local execution budgets. A limit
// observation identifies a rejection, not the amount of remaining capacity.
type Quota struct {
	Remaining           string `json:"remaining"`
	ObservedLimit       string `json:"observed_limit,omitempty"`
	ObservedLimitSource string `json:"observed_limit_source,omitempty"`
}

type ModelResponse struct {
	Message     Message          `json:"message"`
	StopReason  string           `json:"stop_reason"`
	Usage       *Usage           `json:"usage"`
	UsageSource string           `json:"usage_source,omitempty"`
	Quota       *Quota           `json:"quota,omitempty"`
	RequestID   string           `json:"request_id,omitempty"`
	ErrorCode   string           `json:"error_code,omitempty"`
	Context     *ContextDecision `json:"context,omitempty"`
}

// ContextDecision is a local estimate, independent of provider-reported Usage.
type ContextDecision struct {
	EstimatedInput int           `json:"estimated_input"`
	HardLimit      int           `json:"hard_limit"`
	SoftLimit      int           `json:"soft_limit"`
	Attempts       int           `json:"attempts"`
	Budget         ContextBudget `json:"budget"`
}

type ModelRequest struct {
	Instructions    string
	MaxOutputTokens int
	History         []Message
	Tools           []Tool
}

type Provider interface {
	Stream(context.Context, ModelRequest, func(string) error) (*ModelResponse, error)
}

type Broker interface {
	Tools() []Tool
	Invoke(ctx context.Context, call Call, modelResponseEventID string, approve Approve, emit Emit) (message Message, blocked bool, err error)
}

type ApprovalRequest struct {
	Call  Call   `json:"call"`
	Title string `json:"title"`
}

type Approve func(context.Context, string) Decision

type Decision string

const (
	Approved    Decision = "approved"
	Denied      Decision = "denied"
	Unavailable Decision = "unavailable"
	Cancelled   Decision = "cancelled"
)

// Emit records a durable event before returning its correlation ID, except for
// transient model.delta events, which only reach the presentation layer.
type Emit func(kind, parent string, data any) (id string, err error)

type Outcome struct {
	Status string `json:"status"`
	Text   string `json:"text"`
	Error  string `json:"error,omitempty"`
}

type TurnContext struct {
	Budget         ContextBudget
	PriorCalls     map[string]bool
	Guidance       string
	Evidence       string
	ModelLimit     int
	RecordRequests bool
	ToolBudget     *int // Shared with nested broker dispatch when set.
	OutputBytes    int
	ResponseBytes  int
	Compact        func(context.Context, ModelRequest) (history []Message, attempts int, err error)
}

func Turn(ctx context.Context, provider Provider, broker Broker, approve Approve, history []Message, prompt, taskID string, emit Emit, options ...TurnContext) Outcome {
	var window TurnContext
	if len(options) != 0 {
		window = options[0]
	}
	budget := window.Budget
	budget.Source = budget.LimitSource()
	ctx, cancel := context.WithTimeout(ctx, turnTime)
	defer cancel()

	var text strings.Builder
	end := func(err error) Outcome {
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return Outcome{Status: "stopped", Text: text.String(), Error: "turn cancelled"}
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return Outcome{Status: "failed", Text: text.String(), Error: "turn time limit reached"}
		case err != nil:
			return Outcome{Status: "failed", Text: text.String(), Error: err.Error()}
		default:
			return Outcome{Status: "completed", Text: text.String()}
		}
	}

	user := Message{Role: "user", Text: prompt}
	if _, err := emit("user.message", taskID, user); err != nil {
		return end(err)
	}
	history = append(append([]Message(nil), history...), user)
	request := ModelRequest{Instructions: CodingInstructions + window.Guidance, MaxOutputTokens: budget.OutputReserve}
	usedCalls := make(map[string]bool)
	for id := range window.PriorCalls {
		usedCalls[id] = true
	}
	for _, message := range history {
		for _, item := range message.Items {
			if item.Call != nil {
				usedCalls[item.Call.ID] = true
			}
		}
	}
	remaining, models := maxTools, maxModels
	if window.ToolBudget != nil {
		remaining = *window.ToolBudget
	}
	if window.ModelLimit > 0 {
		models = window.ModelLimit
	}
	for round := 0; round < models; round++ {
		if err := ctx.Err(); err != nil {
			return end(err)
		}
		request.History = history
		request.Tools = broker.Tools()
		var attempts int
		if window.Compact != nil {
			var err error
			history, attempts, err = window.Compact(ctx, request)
			if err != nil {
				return end(err)
			}
			request.History = history
		}
		if window.Evidence != "" {
			// Do not journal or compact recalled memory into future turns.
			withEvidence := make([]Message, 0, len(history)+1)
			withEvidence = append(withEvidence, Message{Role: "user", Text: window.Evidence})
			request.History = append(withEvidence, history...)
		}
		estimatedInput := EstimateInput(request)
		if estimatedInput > budget.HardLimit() {
			return end(budget.Exhausted(request, attempts, "the protected or original context exceeds the input limit", emit, taskID))
		}
		if window.RecordRequests {
			if _, err := emit("model.requested", taskID, struct{}{}); err != nil {
				return end(err)
			}
		}
		response, streamErr := provider.Stream(ctx, request, func(delta string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if window.OutputBytes > 0 && len(delta) > window.OutputBytes-text.Len() {
				return errors.New("local output limit reached")
			}
			text.WriteString(delta)
			_, err := emit("model.delta", taskID, struct {
				Text string `json:"text"`
			}{delta})
			return err
		})
		if response == nil {
			return end(streamErr)
		}
		response.Context = &ContextDecision{EstimatedInput: estimatedInput, HardLimit: budget.HardLimit(), SoftLimit: budget.SoftLimit(), Attempts: attempts, Budget: budget}
		if window.ResponseBytes > 0 && jsonSize(response.Message) > window.ResponseBytes {
			response.Message = Message{Role: "assistant"}
			response.StopReason, response.ErrorCode = "incomplete", "local_output_limit"
			streamErr = errors.New("local response envelope limit reached")
		}
		contextRejected := IsContextRejection(response.ErrorCode)
		if contextRejected {
			response.StopReason = "error"
		}
		var calls []Call
		if streamErr == nil && !contextRejected {
			for _, item := range response.Message.Items {
				if item.Call == nil {
					continue
				}
				if item.Call.ID == "" || item.Call.Name == "" {
					streamErr = errors.New("provider returned an invalid tool call")
					break
				}
				if usedCalls[item.Call.ID] {
					streamErr = errors.New("provider repeated a tool call ID")
					break
				}
				usedCalls[item.Call.ID] = true
				calls = append(calls, *item.Call)
			}
			if streamErr != nil {
				response.StopReason = "incomplete"
				response.ErrorCode = "invalid_tool_call"
			}
		}
		if streamErr != nil || contextRejected {
			// Keep safe diagnostics, but never journal an invalid callable
			// response or its opaque continuation as conversation history.
			var safe []Item
			for _, item := range response.Message.Items {
				if item.Call == nil && len(item.Continuation) == 0 {
					safe = append(safe, item)
				}
			}
			response.Message.Items = safe
		}
		modelResponseEventID, err := emit("model.response", taskID, response)
		if contextRejected {
			return end(errors.Join(err, budget.Exhausted(request, attempts, "provider rejected the context window", emit, taskID)))
		}
		if err != nil || streamErr != nil {
			return end(errors.Join(err, streamErr))
		}
		history = append(history, response.Message)
		if len(calls) == 0 {
			return end(nil)
		}
		// Don't start work when no next model round can consume its results.
		if window.ToolBudget != nil {
			remaining = *window.ToolBudget
		}
		remaining -= len(calls)
		if round == models-1 || remaining < 0 {
			return end(errors.New("turn model or tool call limit reached"))
		}
		if window.ToolBudget != nil {
			*window.ToolBudget = remaining
		}
		for _, call := range calls {
			if err := ctx.Err(); err != nil {
				return end(err)
			}
			message, blocked, err := broker.Invoke(ctx, call, modelResponseEventID, approve, emit)
			if err != nil || ctx.Err() != nil {
				return end(err)
			}
			if blocked {
				return Outcome{Status: "approval_required", Text: text.String(), Error: message.Result.Error}
			}
			history = append(history, message)
		}
	}
	return end(errors.New("turn model call limit reached"))
}
