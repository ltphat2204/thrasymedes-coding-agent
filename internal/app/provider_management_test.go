package app_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStandaloneCustomCatalogAndProbe(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APP_TEST_CATALOG_KEY", "fixture-catalog-credential")
	t.Chdir(t.TempDir())
	config := filepath.Join(home, ".config", "thras")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "config.yaml"), []byte(`schema: thras.config/v1
providers:
  catalog-test: {kind: openai-chat-completions, base_url: 'https://catalog.example/api/v1'}
accounts:
  fixture: {endpoint: catalog-test, credential: 'env:APP_TEST_CATALOG_KEY'}
`), 0600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	status := http.StatusOK
	transport := catalogTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Scheme != "https" || r.URL.Host != "catalog.example" || r.Header.Get("Authorization") != "Bearer fixture-catalog-credential" {
			t.Fatalf("unexpected catalog or probe route: %s", r.URL)
		}
		body := `{"data":[{"id":"vendor/model"}]}`
		contentType := "application/json"
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/models":
		case "POST /api/v1/chat/completions":
			defer r.Body.Close()
			var payload struct {
				Model string
				Tools []json.RawMessage
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "vendor/model" || len(payload.Tools) != 1 {
				t.Fatalf("unexpected probe request: %+v, %v", payload, err)
			}
			body = "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"probe-id\",\"type\":\"function\",\"function\":{\"name\":\"probe\",\"arguments\":\"{}\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n"
			contentType = "text/event-stream"
		default:
			t.Fatalf("unexpected provider operation: %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {contentType}}}, nil
	})
	models, err := app.ListModels(ctx, "catalog-test", transport)
	if err != nil || len(models) != 1 || models[0].ID != "vendor/model" || requests != 1 {
		t.Fatalf("catalog = %v, %v; requests = %d", models, err, requests)
	}
	if err := app.ProbeCustomTools(ctx, "catalog-test", "vendor/model", transport); err != nil || requests != 2 {
		t.Fatalf("probe = %v; requests = %d", err, requests)
	}
	status = http.StatusForbidden
	if got, err := app.ListModels(ctx, "catalog-test", transport); got != nil || err == nil || !strings.Contains(err.Error(), "denied authorization (HTTP 403)") || requests != 3 {
		t.Fatalf("rejected catalog = %v, %v; requests = %d", got, err, requests)
	}
	if err := app.ProbeCustomTools(ctx, "missing-endpoint", "vendor/model", transport); err == nil || requests != 3 {
		t.Fatalf("invalid route fell through: %v; requests = %d", err, requests)
	}
}
