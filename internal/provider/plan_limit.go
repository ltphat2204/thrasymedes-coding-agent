package provider

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPlanCooldown = time.Second
	maxPlanCooldown     = 5 * time.Second
)

func (p *OpenAI) streamRejection(ctx context.Context, stream io.Closer, response *http.Response, status int, code, param, detail string) error {
	if p.plan && (status == http.StatusTooManyRequests || code == "subscription_sharing_usage_limit_exceeded" || code == "rate_limit_exceeded" || code == "insufficient_quota") {
		// Close the failed stream and cool down before returning control to the
		// caller. Do not retry inference or infer a quota reset from this delay.
		_ = stream.Close()
		wait := time.NewTimer(planCooldown(response))
		defer wait.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wait.C:
		}
	}
	return p.rejection(status, code, param, detail)
}

func planCooldown(response *http.Response) time.Duration {
	if response == nil {
		return defaultPlanCooldown
	}
	retryAfter := strings.TrimSpace(response.Header.Get("Retry-After"))
	if seconds, err := strconv.ParseUint(retryAfter, 10, 64); err == nil {
		return time.Duration(min(seconds, uint64(maxPlanCooldown/time.Second))) * time.Second
	}
	if until, err := http.ParseTime(retryAfter); err == nil {
		return max(0, min(time.Until(until), maxPlanCooldown))
	}
	return defaultPlanCooldown
}
