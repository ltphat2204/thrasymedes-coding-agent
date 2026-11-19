package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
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
	return res, nil
}

// Don't send custom credentials through ambient proxy configuration.
var customTransport = &http.Transport{
	ForceAttemptHTTP2:     true,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
	IdleConnTimeout:       30 * time.Second,
}
