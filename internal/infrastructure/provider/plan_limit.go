package provider

import (
	"context"
	"errors"
	"io"
	"net/http"

	"thrasymedes/internal/usecase/agent"
)

func responsesLimit(status int, code string) string {
	if status == http.StatusTooManyRequests {
		return "http_429"
	}
	switch code {
	case "subscription_sharing_usage_limit_exceeded", "rate_limit_exceeded", "insufficient_quota":
		if status == 0 {
			return "stream_" + code
		}
		return "http_limit_error"
	default:
		return ""
	}
}

func (p *OpenAI) streamRejection(ctx context.Context, stream io.Closer, response *http.Response, result *agent.ModelResponse, status int, code, param, detail string) (*agent.ModelResponse, error) {
	rejection := p.rejection(status, code, param, detail)
	if (status == 0 || status == 400 || status == 413) && responsesLimit(status, code) == "" && agent.IsContextRejection(code) && !p.hasSecret(code) {
		if result == nil {
			result = p.diagnostic(response, nil)
		}
		result.ErrorCode = code
		return result, errors.New("Responses rejected the model input context length")
	}
	if limit := responsesLimit(status, code); limit != "" {
		if result == nil {
			result = p.diagnostic(response, nil)
		}
		result.Quota = &agent.Quota{Remaining: "unknown", ObservedLimit: limit, ObservedLimitSource: "locally-observed"}
		if p.plan {
			// Persist the observation before waiting so even a cancelled CLI
			// cannot lift the cooldown for the next invocation.
			_ = stream.Close()
			delay, err := p.cooldown.observe(response)
			rejection = errors.Join(rejection, err, waitCooldown(ctx, delay))
		}
	}
	return result, rejection
}
