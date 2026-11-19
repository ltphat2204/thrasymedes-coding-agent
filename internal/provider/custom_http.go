package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (r CustomRoute) request(ctx context.Context, transport http.RoundTripper, method, resource string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, r.baseURL+resource, body)
	if err != nil {
		return nil, errors.New("could not prepare custom endpoint request")
	}
	req.Header.Set("Authorization", "Bearer "+r.credential)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	if transport == nil {
		transport = customTransport
	}
	client := http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("custom endpoint request failed; check endpoint connectivity")
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		res.Body.Close()
		return nil, errors.New("custom endpoint redirect refused")
	}
	if method == http.MethodPost && res.StatusCode == http.StatusTooManyRequests {
		// No retry or reassignment. Don't let an unread error body extend the
		// cooldown, and give the adapter the status for its normal reporting.
		res.Body.Close()
		res.Body = http.NoBody
		if err := waitCustomCooldown(ctx, res.Header.Get("Retry-After")); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func waitCustomCooldown(ctx context.Context, retryAfter string) error {
	const maxCooldown = 5 * time.Second
	delay := time.Second
	retryAfter = strings.TrimSpace(retryAfter)
	if seconds, err := strconv.ParseUint(retryAfter, 10, 64); err == nil {
		delay = time.Duration(min(seconds, uint64(maxCooldown/time.Second))) * time.Second
	} else if errors.Is(err, strconv.ErrRange) {
		delay = maxCooldown
	} else if until, err := http.ParseTime(retryAfter); err == nil {
		delay = max(0, min(time.Until(until), maxCooldown))
	}
	if err := ctx.Err(); err != nil || delay == 0 {
		return err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Don't send custom credentials through ambient proxy configuration.
var customTransport = &http.Transport{
	ForceAttemptHTTP2:     true,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
	IdleConnTimeout:       30 * time.Second,
}
