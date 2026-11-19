// Package provider adapts OpenAI Responses to the agent's model boundary.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

const maxResponseBytes = 1 << 20
const chatGPTToolNamespace = "thras"

type OpenAI struct {
	service  responses.ResponseService
	model    string
	secrets  []string
	plan     bool
	cooldown cooldown
}

func NewOpenAI(model, key string, transport http.RoundTripper) *OpenAI {
	return newResponses(model, key, transport, false, key)
}

func NewChatGPTResponses(model, accessToken string, transport http.RoundTripper, secrets ...string) *OpenAI {
	return newResponses(model, accessToken, transport, true, secrets...)
}

func newResponses(model, key string, transport http.RoundTripper, plan bool, secrets ...string) *OpenAI {
	if transport == nil {
		transport = http.DefaultTransport
	}
	client := &http.Client{
		Transport: boundedTransport{transport},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	// Use the service constructor rather than loading SDK environment defaults:
	// one key, fixed origin, no ambient headers/accounts and no SDK retries.
	service := responses.NewResponseService(option.WithAPIKey(key),
		option.WithBaseURL(ChatGPTEndpoint+"/"), option.WithMaxRetries(0), option.WithHTTPClient(client))
	return &OpenAI{service: service, model: model, secrets: secrets, plan: plan}
}

func (p *OpenAI) Stream(ctx context.Context, request agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
	input, err := p.project(request.History)
	if err != nil {
		return nil, err
	}
	params := responses.ResponseNewParams{
		Model:        shared.ResponsesModel(p.model),
		Input:        responses.ResponseNewParamsInputUnion{OfInputItemList: input},
		Instructions: openai.String(p.redact(request.Instructions)),
		Store:        openai.Bool(false),
		Include:      []responses.ResponseIncludable{responses.ResponseIncludableReasoningEncryptedContent},
	}
	if p.plan {
		if len(request.Tools) > 0 {
			group := &responses.NamespaceToolParam{Name: chatGPTToolNamespace, Description: "Thrasymedes Tool Broker workspace operations"}
			for _, tool := range request.Tools {
				group.Tools = append(group.Tools, responses.NamespaceToolToolUnionParam{OfFunction: &responses.NamespaceToolToolFunctionParam{
					Name: tool.Name, Description: openai.String(tool.Description), Parameters: tool.Schema, Strict: openai.Bool(true),
				}})
			}
			params.Tools = []responses.ToolUnionParam{{OfNamespace: group}}
		}
	} else {
		params.MaxOutputTokens = openai.Int(2048)
		for _, tool := range request.Tools {
			params.Tools = append(params.Tools, responses.ToolUnionParam{OfFunction: &responses.FunctionToolParam{
				Name: tool.Name, Description: openai.String(tool.Description), Parameters: tool.Schema, Strict: openai.Bool(true),
			}})
		}
	}
	var httpResponse *http.Response
	stream := p.service.NewStreaming(ctx, params, option.WithResponseInto(&httpResponse))
	defer stream.Close()
	if httpResponse != nil && httpResponse.StatusCode >= 300 && httpResponse.StatusCode < 400 {
		return nil, errors.New("OpenAI Responses redirect refused")
	}

	var pending string
	var encryptedByID map[string]string
	displayed := false
	push := func(chunk string, flush bool) error {
		// Hold any suffix that could be the start of the credential, so splitting
		// it across arbitrarily many deltas cannot bypass redaction.
		clean := p.redact(pending + chunk)
		pending = ""
		if !flush {
			hold := 0
			for _, secret := range p.secrets {
				for n := min(len(clean), len(secret)-1); n > hold; n-- {
					if strings.HasSuffix(clean, secret[:n]) {
						hold = n
						break
					}
				}
			}
			pending, clean = clean[len(clean)-hold:], clean[:len(clean)-hold]
		}
		if clean == "" {
			return nil
		}
		displayed = true
		return emit(clean)
	}

	for stream.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		event := stream.Current()
		switch event.Type {
		case "response.output_text.delta", "response.refusal.delta":
			if err := push(event.Delta, false); err != nil {
				return nil, err
			}
		case "response.output_item.done":
			item := event.Item
			if item.Type == "reasoning" && item.ID != "" && item.EncryptedContent != "" {
				if encryptedByID == nil {
					encryptedByID = make(map[string]string)
				}
				encryptedByID[item.ID] = item.EncryptedContent
			}
		case "response.completed", "response.incomplete", "response.failed":
			result := p.diagnostic(httpResponse, usage(event.Response.Usage))
			code := string(event.Response.Error.Code)
			if event.Type == "response.failed" || (event.Type == "response.incomplete" && responsesLimit(0, code) != "") {
				result.ErrorCode = p.safePlanErrorCode(code)
				return p.streamRejection(ctx, stream, httpResponse, result, 0, code, "", event.Response.Error.Message)
			}
			if event.Type == "response.incomplete" {
				result.StopReason = "incomplete"
				return result, errors.New("OpenAI produced an incomplete response (output limit or content filter)")
			}
			if event.Response.Status != "completed" || !event.Response.JSON.Output.Valid() {
				return result, errors.New("OpenAI returned an invalid completion")
			}
			// The final response has the complete, indexed output items. Never
			// dispatch argument fragments or even a done call on its own.
			items, parseErr := p.items(event.Response.Output, encryptedByID)
			if parseErr != nil {
				return result, parseErr
			}
			result.Message.Items = items
			result.StopReason = "final"
			for _, item := range items {
				if item.Call != nil {
					result.StopReason = "tool_calls"
					break
				}
				if item.Refusal != "" {
					result.StopReason = "refusal"
				}
			}
			if !displayed && pending == "" {
				for _, item := range items {
					if err := push(item.Text+item.Refusal, false); err != nil {
						return result, err
					}
				}
			}
			return result, push("", true)
		case "error":
			var diagnostic *agent.ModelResponse
			if p.plan {
				diagnostic = p.diagnostic(httpResponse, usage(event.Response.Usage))
				diagnostic.ErrorCode = p.safePlanErrorCode(event.Code)
			}
			return p.streamRejection(ctx, stream, httpResponse, diagnostic, 0, event.Code, event.Param, event.Message)
		}
	}
	if err := stream.Err(); err != nil {
		var diagnostic *agent.ModelResponse
		if p.plan && httpResponse != nil && httpResponse.StatusCode >= 400 {
			diagnostic = p.diagnostic(httpResponse, nil)
		}
		var apiErr *openai.Error
		if errors.As(err, &apiErr) {
			if diagnostic != nil {
				diagnostic.ErrorCode = p.safePlanErrorCode(apiErr.Code)
			}
			return p.streamRejection(ctx, stream, httpResponse, diagnostic, apiErr.StatusCode, apiErr.Code, apiErr.Param, apiErr.Message)
		}
		if httpResponse != nil && httpResponse.StatusCode >= 400 {
			return p.streamRejection(ctx, stream, httpResponse, diagnostic, httpResponse.StatusCode, "", "", "")
		}
		return nil, errors.New("OpenAI Responses request or stream failed; check network connectivity and the configured model")
	}
	return nil, errors.New("OpenAI stream ended without a completed response; no pending tools were run")
}

func (p *OpenAI) diagnostic(response *http.Response, reportedUsage *agent.Usage) *agent.ModelResponse {
	result := &agent.ModelResponse{Message: agent.Message{Role: "assistant"}, StopReason: "error", Usage: reportedUsage}
	if response != nil {
		result.RequestID = p.requestID(response)
	}
	if p.plan {
		// Token usage describes this response, not the account or app quota.
		result.Quota = &agent.Quota{Remaining: "unknown"}
		if reportedUsage != nil {
			result.UsageSource = "provider-reported"
		}
	}
	return result
}

func (p *OpenAI) safePlanErrorCode(code string) string {
	if !p.plan || p.hasSecret(code) {
		return ""
	}
	switch code {
	case "subscription_sharing_user_not_eligible", "subscription_sharing_usage_limit_exceeded",
		"subscription_sharing_usage_unavailable", "subscription_sharing_user_unavailable",
		"subscription_sharing_unsupported_capability", "subscription_sharing_route_not_supported",
		"subscription_sharing_invalid_user", "chatpass_v2_scope_not_authorized",
		"chatpass_v2_invalid_authorization_context", "invalid_api_key", "rate_limit_exceeded", "insufficient_quota":
		return code
	default:
		return ""
	}
}

func (p *OpenAI) requestID(response *http.Response) string {
	id := response.Header.Get("x-request-id")
	if p.plan && (len(id) > 128 || strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) >= 0) {
		return ""
	}
	return p.redact(id)
}

type reasoning struct {
	ID        string `json:"id"`
	Encrypted string `json:"encrypted_content"`
}

func (p *OpenAI) items(output []responses.ResponseOutputItemUnion, encryptedByID map[string]string) ([]agent.Item, error) {
	var items []agent.Item
	for _, item := range output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				switch part.Type {
				case "output_text":
					items = append(items, agent.Item{Text: p.redact(part.Text)})
				case "refusal":
					items = append(items, agent.Item{Refusal: p.redact(part.Refusal)})
				default:
					return nil, errors.New("OpenAI returned unsupported assistant content; select a text Responses model")
				}
			}
		case "function_call":
			call := item.AsFunctionCall()
			if !customName.MatchString(call.CallID) || !customName.MatchString(call.Name) || (call.Status != "" && call.Status != "completed") {
				return nil, errors.New("OpenAI returned an incomplete function call")
			}
			if p.plan {
				if call.Namespace != chatGPTToolNamespace {
					return nil, errors.New("ChatGPT returned a call outside the Thrasymedes tool namespace; no pending tools were run")
				}
				if !json.Valid([]byte(call.Arguments)) {
					return nil, errors.New("ChatGPT returned incomplete or malformed function arguments; no pending tools were run")
				}
			}
			if p.hasSecret(call.CallID) || p.hasSecret(call.Name) || p.hasSecret(call.Arguments) {
				return nil, errors.New("OpenAI returned a credential in a tool call; no pending tools were run")
			}
			if err := p.checkEscapedArguments(call.Arguments); err != nil {
				return nil, err
			}
			items = append(items, agent.Item{Call: &agent.Call{ID: call.CallID, Name: call.Name, Arguments: call.Arguments}})
		case "reasoning":
			encrypted := encryptedByID[item.ID]
			if encrypted == "" {
				encrypted = item.EncryptedContent
			}
			if encrypted == "" {
				continue
			}
			if item.ID == "" || p.hasSecret(encrypted) || p.hasSecret(item.ID) {
				return nil, errors.New("OpenAI returned unsafe continuation metadata")
			}
			data, _ := json.Marshal(reasoning{ID: item.ID, Encrypted: encrypted})
			items = append(items, agent.Item{Continuation: data})
		default:
			return nil, errors.New("OpenAI returned an unsupported output item; select a Responses model with function calling")
		}
	}
	return items, nil
}

// Inspect every decoded string, including object keys and overwritten values.
// Leave unescaped malformed arguments to the broker after the raw check.
func (p *OpenAI) checkEscapedArguments(args string) error {
	if !strings.Contains(args, `\`) {
		return nil
	}
	if !json.Valid([]byte(args)) {
		return errors.New("OpenAI returned malformed escaped tool arguments; no pending tools were run")
	}
	decoder := json.NewDecoder(strings.NewReader(args))
	decoder.UseNumber()
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("OpenAI returned malformed escaped tool arguments; no pending tools were run")
		}
		if text, ok := token.(string); ok && p.hasSecret(text) {
			return errors.New("OpenAI returned a credential in a tool call; no pending tools were run")
		}
	}
}

func (p *OpenAI) project(history []agent.Message) ([]responses.ResponseInputItemUnionParam, error) {
	var input []responses.ResponseInputItemUnionParam
	for _, message := range history {
		switch message.Role {
		case "user":
			input = append(input, responses.ResponseInputItemParamOfMessage(p.redact(message.Text), responses.EasyInputMessageRoleUser))
		case "assistant":
			var text strings.Builder
			flushText := func() {
				if text.Len() > 0 {
					input = append(input, responses.ResponseInputItemParamOfMessage(p.redact(text.String()), responses.EasyInputMessageRoleAssistant))
					text.Reset()
				}
			}
			for _, item := range message.Items {
				switch {
				case item.Call != nil:
					flushText()
					call := item.Call
					if !customName.MatchString(call.ID) || !customName.MatchString(call.Name) || p.hasSecret(call.ID) || p.hasSecret(call.Name) ||
						p.hasSecret(call.Arguments) || p.checkEscapedArguments(call.Arguments) != nil {
						return nil, errors.New("unsafe tool call in OpenAI continuation history")
					}
					part := responses.ResponseInputItemParamOfFunctionCall(call.Arguments, call.ID, call.Name)
					if p.plan {
						part.OfFunctionCall.Namespace = openai.String(chatGPTToolNamespace)
					}
					input = append(input, part)
				case len(item.Continuation) > 0:
					flushText()
					var state reasoning
					if err := json.Unmarshal(item.Continuation, &state); err != nil || state.ID == "" || state.Encrypted == "" ||
						p.hasSecret(state.ID) || p.hasSecret(state.Encrypted) {
						return nil, errors.New("invalid OpenAI continuation metadata")
					}
					part := responses.ResponseInputItemParamOfReasoning(state.ID, []responses.ResponseReasoningItemSummaryParam{})
					part.OfReasoning.EncryptedContent = openai.String(state.Encrypted)
					input = append(input, part)
				default:
					text.WriteString(item.Text)
					text.WriteString(item.Refusal)
				}
			}
			flushText()
		case "tool":
			if message.Result == nil || !customName.MatchString(message.CallID) || p.hasSecret(message.CallID) {
				return nil, errors.New("unsafe tool result in OpenAI continuation history")
			}
			data, err := marshalRedactedResult(message.Result, p.redact)
			if err != nil {
				return nil, errors.New("could not encode tool result")
			}
			part := responses.ResponseInputItemParamOfFunctionCallOutput(string(data))
			part.OfFunctionCallOutput.CallID = openai.String(message.CallID)
			input = append(input, part)
		default:
			return nil, errors.New("unsupported message in session history")
		}
	}
	return input, nil
}

func usage(u responses.ResponseUsage) *agent.Usage {
	present := func(field interface{ Valid() bool }, n int64) *int64 {
		if field.Valid() {
			return &n
		}
		return nil
	}
	result := agent.Usage{
		InputTokens:      present(u.JSON.InputTokens, u.InputTokens),
		OutputTokens:     present(u.JSON.OutputTokens, u.OutputTokens),
		TotalTokens:      present(u.JSON.TotalTokens, u.TotalTokens),
		CachedTokens:     present(u.InputTokensDetails.JSON.CachedTokens, u.InputTokensDetails.CachedTokens),
		CacheWriteTokens: present(u.InputTokensDetails.JSON.CacheWriteTokens, u.InputTokensDetails.CacheWriteTokens),
		ReasoningTokens:  present(u.OutputTokensDetails.JSON.ReasoningTokens, u.OutputTokensDetails.ReasoningTokens),
	}
	if result == (agent.Usage{}) {
		return nil
	}
	return &result
}

func (p *OpenAI) rejection(status int, code, param, detail string) error {
	if p.plan {
		return chatGPTRejection(status, code, param, detail, "Responses request")
	}
	return rejection(status, code, param, detail)
}

func rejection(status int, code, param, detail string) error {
	// Classify with provider details, never print those details (or SDK
	// request dumps), as they can echo request content or credentials.
	detail = strings.ToLower(detail)
	switch {
	case status == 401 || status == 403 || code == "invalid_api_key":
		return errors.New("OpenAI denied authorization; check OPENAI_API_KEY and model access")
	case status == 429 || code == "rate_limit_exceeded" || code == "insufficient_quota":
		return errors.New("OpenAI rate limit or quota reached; check the configured account")
	case status == 404 || code == "model_not_found" || code == "invalid_model" || param == "model":
		return errors.New("OpenAI model not found or unavailable to this account; choose a valid --model")
	case code == "context_length_exceeded":
		return errors.New("OpenAI model context limit exceeded; shorten the prompt or choose a larger-context --model")
	case strings.Contains(param, "tool") || strings.Contains(param, "stream") || strings.Contains(detail, "not support") || code == "unsupported_value" || code == "unsupported_parameter":
		return errors.New("OpenAI model does not support the required Responses streaming or function calling; choose a compatible --model")
	case status >= 500 || code == "server_error":
		return errors.New("OpenAI Responses service failed; try again later")
	default:
		return errors.New("OpenAI rejected the Responses request; check account access and choose a compatible --model")
	}
}

func (p *OpenAI) redact(s string) string {
	return textsafe.Redact(s, p.secrets...)
}

func (p *OpenAI) hasSecret(s string) bool { return textsafe.ContainsSecret(s, p.secrets...) }

type boundedTransport struct{ next http.RoundTripper }

func (t boundedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.next.RoundTrip(request)
	if err == nil && response.Body != nil {
		response.Body = boundedBody{Reader: io.LimitReader(response.Body, maxResponseBytes), Closer: response.Body}
	}
	return response, err
}

type boundedBody struct {
	io.Reader
	io.Closer
}
