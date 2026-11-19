package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/openai/openai-go/v3/packages/ssestream"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

type CustomChat struct {
	route     CustomRoute
	transport http.RoundTripper
	cooldown  cooldown
}

func (r CustomRoute) CheckCooldown(workspace string) error {
	return (cooldown{workspace, r.quotaScope}).check()
}

func (r CustomRoute) ChatModel(workspace string, transport http.RoundTripper) *CustomChat {
	return &CustomChat{route: r, transport: transport, cooldown: cooldown{workspace, r.quotaScope}}
}

type chatMessage struct {
	Role       string              `json:"role"`
	Content    string              `json:"content"`
	Refusal    string              `json:"refusal,omitempty"`
	ToolCalls  []chatFunctionEntry `json:"tool_calls,omitempty"`
	ToolCallID string              `json:"tool_call_id,omitempty"`
}

func (p *CustomChat) project(request agent.ModelRequest) ([]chatMessage, error) {
	messages := []chatMessage{{Role: "system", Content: p.redact(request.Instructions)}}
	for _, message := range request.History {
		switch message.Role {
		case "user":
			messages = append(messages, chatMessage{Role: "user", Content: p.redact(message.Text)})
		case "assistant":
			assistant := chatMessage{Role: "assistant"}
			var content, refusal strings.Builder
			for _, item := range message.Items {
				content.WriteString(item.Text)
				refusal.WriteString(item.Refusal)
				if call := item.Call; call != nil {
					if p.unsafeChatCall(call.ID, call.Name, call.Arguments) {
						return nil, errors.New("unsafe tool call in custom Chat Completions history")
					}
					assistant.ToolCalls = append(assistant.ToolCalls, chatFunctionEntry{ID: call.ID, Type: "function",
						Function: chatFunction{Name: call.Name, Arguments: call.Arguments}})
				}
			}
			assistant.Content, assistant.Refusal = p.redact(content.String()), p.redact(refusal.String())
			messages = append(messages, assistant)
		case "tool":
			if message.Result == nil || p.redact(message.CallID) != message.CallID {
				return nil, errors.New("unsafe tool result in custom Chat Completions history")
			}
			data, err := marshalRedactedResult(message.Result, p.redact)
			if err != nil {
				return nil, errors.New("could not encode custom Chat Completions tool result")
			}
			messages = append(messages, chatMessage{Role: "tool", Content: string(data), ToolCallID: message.CallID})
		default:
			return nil, errors.New("unsupported message in custom Chat Completions history")
		}
	}
	return messages, nil
}

func (p *CustomChat) Stream(ctx context.Context, request agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
	if err := p.cooldown.check(); err != nil {
		return nil, err
	}
	messages, err := p.project(request)
	if err != nil {
		return nil, err
	}
	var tools []chatFunctionEntry
	for _, tool := range request.Tools {
		tools = append(tools, chatFunctionEntry{Type: "function", Function: chatFunction{
			Name: tool.Name, Description: tool.Description, Parameters: tool.Schema,
		}})
	}
	type streamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	}
	body, err := json.Marshal(struct {
		Model         string              `json:"model"`
		Stream        bool                `json:"stream"`
		StreamOptions streamOptions       `json:"stream_options"`
		Messages      []chatMessage       `json:"messages"`
		Tools         []chatFunctionEntry `json:"tools,omitempty"`
	}{p.route.Model, true, streamOptions{IncludeUsage: true}, messages, tools})
	if err != nil {
		return nil, errors.New("could not encode custom Chat Completions request")
	}
	res, err := p.route.request(ctx, p.transport, http.MethodPost, "/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	result := &agent.ModelResponse{Message: agent.Message{Role: "assistant"}, StopReason: "incomplete", Quota: &agent.Quota{Remaining: "unknown"}}
	requestID := res.Header.Get("x-request-id")
	if customName.MatchString(requestID) && p.redact(requestID) == requestID {
		result.RequestID = requestID
	}
	if res.StatusCode != http.StatusOK {
		var problem chatError
		if res.StatusCode != http.StatusTooManyRequests {
			problem = readChatError(res.Body)
		}
		return result, p.recordLimit(ctx, res, result, customChatRejection(result, res.StatusCode, problem))
	}
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if media != "text/event-stream" {
		return result, errors.New("custom endpoint did not return a Chat Completions event stream")
	}
	// Reject repeats before the loop records a response; otherwise a duplicate
	// could make the earlier completed call/result pair ambiguous on resume.
	priorCalls := make(map[string]bool)
	for _, message := range messages {
		for _, call := range message.ToolCalls {
			priorCalls[call.ID] = true
		}
	}
	res.Body = boundedBody{Reader: io.LimitReader(res.Body, maxResponseBytes), Closer: res.Body}
	response, err := p.consume(ctx, ssestream.NewDecoder(res), result, priorCalls, emit)
	return response, p.recordLimit(ctx, res, response, err)
}

func (p *CustomChat) recordLimit(ctx context.Context, res *http.Response, result *agent.ModelResponse, rejection error) error {
	if result == nil || result.Quota.ObservedLimit == "" {
		return rejection
	}
	result.Quota.ObservedLimitSource = "locally-observed"
	_ = res.Body.Close()
	delay, err := p.cooldown.observe(res)
	if res.StatusCode == http.StatusTooManyRequests {
		return errors.Join(rejection, err, waitCooldown(ctx, delay))
	}
	return errors.Join(rejection, err)
}

type chatChunk struct {
	Choices []struct {
		Index *int `json:"index"`
		Delta *struct {
			Role         string          `json:"role"`
			Content      string          `json:"content"`
			Refusal      string          `json:"refusal"`
			ToolCalls    []chatCallDelta `json:"tool_calls"`
			FunctionCall json.RawMessage `json:"function_call"`
		} `json:"delta"`
		Finish string `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage      `json:"usage"`
	Error json.RawMessage `json:"error"`
}

type chatUsage struct {
	Prompt        *int64 `json:"prompt_tokens"`
	Completion    *int64 `json:"completion_tokens"`
	Total         *int64 `json:"total_tokens"`
	PromptDetails struct {
		Cached *int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

func (u chatUsage) normalize() *agent.Usage {
	present := func(n *int64) *int64 {
		if n == nil || *n < 0 {
			return nil
		}
		return n
	}
	usage := agent.Usage{InputTokens: present(u.Prompt), OutputTokens: present(u.Completion), TotalTokens: present(u.Total),
		CachedTokens: present(u.PromptDetails.Cached), ReasoningTokens: present(u.CompletionDetails.Reasoning)}
	if usage == (agent.Usage{}) {
		return nil
	}
	return &usage
}

func (p *CustomChat) consume(ctx context.Context, stream ssestream.Decoder, result *agent.ModelResponse, priorCalls map[string]bool, emit func(string) error) (*agent.ModelResponse, error) {
	var finish string
	var calls pendingChatCalls
	var text strings.Builder
	var pending string
	refusal := false
	push := func(delta string, flush bool) error {
		clean := p.redact(pending + delta)
		pending = ""
		if !flush {
			// Retain partial credential prefixes across SSE chunks, rather than
			// emitting them before we can recognize a secret split by the server.
			key := p.route.credential
			for n := min(len(clean), len(key)-1); n > 0; n-- {
				if strings.HasSuffix(clean, key[:n]) {
					pending, clean = clean[len(clean)-n:], clean[:len(clean)-n]
					break
				}
			}
		}
		if clean == "" {
			return nil
		}
		text.WriteString(clean)
		return emit(clean)
	}
	incomplete := errors.New("custom Chat Completions stream ended without a complete response; no pending tools were run")
	for stream.Next() {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		event := stream.Event()
		data := bytes.TrimSpace(event.Data)
		if event.Type == "error" {
			return result, customChatRejection(result, 0, readChatError(bytes.NewReader(data)))
		}
		if bytes.Equal(data, []byte("[DONE]")) {
			if finish == "" {
				return result, incomplete
			}
			items, err := calls.complete(p, priorCalls)
			if err != nil {
				return result, err
			}
			if err := push("", true); err != nil {
				return result, err
			}
			switch {
			case len(items) > 0:
				if text.Len() != 0 {
					items = append([]agent.Item{{Text: text.String()}}, items...)
				}
				result.Message.Items = items
				result.StopReason = "tool_calls"
			case refusal:
				result.Message.Items = []agent.Item{{Refusal: text.String()}}
				result.StopReason = "refusal"
			default:
				result.Message.Items = []agent.Item{{Text: text.String()}}
				result.StopReason = "final"
			}
			return result, nil
		}
		var chunk chatChunk
		// encoding/json replaces malformed UTF-8 instead of rejecting it. A
		// repaired event must not make an otherwise valid call batch runnable.
		if !utf8.Valid(data) || json.Unmarshal(data, &chunk) != nil {
			return result, invalidChatStream
		}
		if chunk.Usage != nil {
			if usage := chunk.Usage.normalize(); usage != nil {
				result.Usage, result.UsageSource = usage, "provider-reported"
			}
		}
		if hasChatField(chunk.Error) {
			return result, customChatRejection(result, 0, readChatError(bytes.NewReader(data)))
		}
		if len(chunk.Choices) == 0 && chunk.Usage != nil {
			continue
		}
		if len(chunk.Choices) != 1 || finish != "" {
			return result, invalidChatStream
		}
		choice := chunk.Choices[0]
		if choice.Index == nil || *choice.Index != 0 || choice.Delta == nil ||
			(choice.Delta.Role != "" && choice.Delta.Role != "assistant") || hasChatField(choice.Delta.FunctionCall) {
			return result, invalidChatStream
		}
		for _, delta := range choice.Delta.ToolCalls {
			if err := calls.add(delta); err != nil {
				return result, err
			}
		}
		refusal = refusal || choice.Delta.Refusal != ""
		if err := push(choice.Delta.Content+choice.Delta.Refusal, false); err != nil {
			return result, err
		}
		switch choice.Finish {
		case "":
		case "stop", "tool_calls":
			if (choice.Finish == "tool_calls") != (len(calls) != 0) || (refusal && len(calls) != 0) {
				return result, invalidChatStream
			}
			finish = choice.Finish
		case "length", "content_filter":
			return result, errors.New("custom model response incomplete due to an output limit or content filter; no pending tools were run")
		default:
			return result, invalidChatStream
		}
	}
	return result, incomplete
}

func (p *CustomChat) redact(s string) string { return textsafe.Redact(s, p.route.credential) }

func hasChatField(data json.RawMessage) bool { return len(data) > 0 && string(data) != "null" }

type chatError struct {
	Code  string `json:"code"`
	Param string `json:"param"`
}

func readChatError(body io.Reader) chatError {
	var envelope struct{ Error chatError }
	data, _ := io.ReadAll(io.LimitReader(body, 16<<10))
	_ = json.Unmarshal(data, &envelope)
	return envelope.Error
}

func customChatRejection(result *agent.ModelResponse, status int, problem chatError) error {
	result.StopReason = "error"
	var message string
	switch {
	case status == 401 || status == 403:
		message = "custom endpoint denied authorization; check the configured credential and model access"
	case status == 429 || problem.Code == "rate_limit_exceeded" || problem.Code == "insufficient_quota":
		message = "custom endpoint rate limit or quota reached (locally observed); check the selected account"
		switch {
		case status == http.StatusTooManyRequests:
			result.Quota.ObservedLimit = "http_429"
		case status == 0:
			// Only these two classified codes may reach the trace.
			result.Quota.ObservedLimit = "stream_" + problem.Code
		default:
			result.Quota.ObservedLimit = "http_limit_error"
		}
	case status >= 500:
		message = "custom endpoint is unavailable; try again later"
	case status == 404 || problem.Param == "model" || problem.Code == "model_not_found" || problem.Code == "invalid_model":
		message = "custom model not found or unavailable; check the configured model ID, API base, and access"
	default:
		message = "custom endpoint rejected Chat Completions; check model access and streaming or tool support"
	}
	if status != 0 {
		return fmt.Errorf("%s (HTTP %d)", message, status)
	}
	return errors.New(message)
}
