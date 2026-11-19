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

	"github.com/openai/openai-go/v3/packages/ssestream"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

type CustomChat struct {
	route     CustomRoute
	transport http.RoundTripper
}

func (r CustomRoute) ChatModel(transport http.RoundTripper) *CustomChat {
	return &CustomChat{route: r, transport: transport}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (p *CustomChat) project(request agent.ModelRequest) ([]chatMessage, error) {
	messages := []chatMessage{{Role: "system", Content: request.Instructions}}
	for _, message := range request.History {
		switch message.Role {
		case "user":
			messages = append(messages, chatMessage{Role: "user", Content: p.redact(message.Text)})
		case "assistant":
			var content strings.Builder
			for _, item := range message.Items {
				content.WriteString(item.Text)
				content.WriteString(item.Refusal)
			}
			messages = append(messages, chatMessage{Role: "assistant", Content: p.redact(content.String())})
		default:
			return nil, errors.New("unsupported message in custom Chat Completions history")
		}
	}
	return messages, nil
}

func (p *CustomChat) Stream(ctx context.Context, request agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
	messages, err := p.project(request)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(struct {
		Model    string        `json:"model"`
		Stream   bool          `json:"stream"`
		Messages []chatMessage `json:"messages"`
	}{p.route.Model, true, messages})
	if err != nil {
		return nil, errors.New("could not encode custom Chat Completions request")
	}
	res, err := p.route.request(ctx, p.transport, http.MethodPost, "/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, customChatRejection(res.StatusCode, readChatError(res.Body))
	}
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if media != "text/event-stream" {
		return nil, errors.New("custom endpoint did not return a Chat Completions event stream")
	}
	res.Body = boundedBody{Reader: io.LimitReader(res.Body, maxResponseBytes), Closer: res.Body}
	return p.consume(ctx, ssestream.NewDecoder(res), res.Header.Get("x-request-id"), emit)
}

type chatChunk struct {
	Choices []struct {
		Index *int `json:"index"`
		Delta *struct {
			Role         string          `json:"role"`
			Content      string          `json:"content"`
			Refusal      string          `json:"refusal"`
			ToolCalls    json.RawMessage `json:"tool_calls"`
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

func (p *CustomChat) consume(ctx context.Context, stream ssestream.Decoder, requestID string, emit func(string) error) (*agent.ModelResponse, error) {
	result := &agent.ModelResponse{Message: agent.Message{Role: "assistant"}, StopReason: "incomplete"}
	if customName.MatchString(requestID) && p.redact(requestID) == requestID {
		result.RequestID = requestID
	}
	var finish string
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
	invalid := errors.New("custom endpoint returned an invalid Chat Completions stream; no pending tools were run")
	incomplete := errors.New("custom Chat Completions stream ended without a complete response; no pending tools were run")
	for stream.Next() {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		event := stream.Event()
		data := bytes.TrimSpace(event.Data)
		if event.Type == "error" {
			result.StopReason = "error"
			return result, customChatRejection(0, readChatError(bytes.NewReader(data)))
		}
		if bytes.Equal(data, []byte("[DONE]")) {
			if finish == "" {
				return result, incomplete
			}
			if err := push("", true); err != nil {
				return result, err
			}
			if refusal {
				result.Message.Items = []agent.Item{{Refusal: text.String()}}
				result.StopReason = "refusal"
			} else {
				result.Message.Items = []agent.Item{{Text: text.String()}}
				result.StopReason = "final"
			}
			return result, nil
		}
		var chunk chatChunk
		if json.Unmarshal(data, &chunk) != nil {
			return result, invalid
		}
		if hasChatField(chunk.Error) {
			result.StopReason = "error"
			return result, customChatRejection(0, readChatError(bytes.NewReader(data)))
		}
		if chunk.Usage != nil {
			u := chunk.Usage
			result.Usage = &agent.Usage{InputTokens: u.Prompt, OutputTokens: u.Completion, TotalTokens: u.Total,
				CachedTokens: u.PromptDetails.Cached, ReasoningTokens: u.CompletionDetails.Reasoning}
		}
		if len(chunk.Choices) == 0 && chunk.Usage != nil {
			continue
		}
		if len(chunk.Choices) != 1 || finish != "" {
			return result, invalid
		}
		choice := chunk.Choices[0]
		if choice.Index == nil || *choice.Index != 0 || choice.Delta == nil ||
			(choice.Delta.Role != "" && choice.Delta.Role != "assistant") ||
			hasChatField(choice.Delta.FunctionCall) || hasChatField(choice.Delta.ToolCalls) {
			return result, invalid
		}
		refusal = refusal || choice.Delta.Refusal != ""
		if err := push(choice.Delta.Content+choice.Delta.Refusal, false); err != nil {
			return result, err
		}
		switch choice.Finish {
		case "", "stop":
			finish = choice.Finish
		case "length", "content_filter":
			return result, errors.New("custom model response incomplete due to an output limit or content filter; no pending tools were run")
		default:
			return result, invalid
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

func customChatRejection(status int, problem chatError) error {
	var message string
	switch {
	case status == 401 || status == 403:
		message = "custom endpoint denied authorization; check the configured credential and model access"
	case status == 429 || problem.Code == "rate_limit_exceeded" || problem.Code == "insufficient_quota":
		message = "custom endpoint rate limit or quota reached; check the selected account"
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
