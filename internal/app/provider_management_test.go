package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/sessionruntime"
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
	probeArguments := "{}"
	probeCalls := 1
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
			deadline, bounded := r.Context().Deadline()
			if !bounded || time.Until(deadline) > 20*time.Second {
				t.Error("probe must have an application-owned 20 second bound")
			}
			defer r.Body.Close()
			var payload struct {
				Model string
				Tools []json.RawMessage
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "vendor/model" || len(payload.Tools) != 1 {
				t.Fatalf("unexpected probe request: %+v, %v", payload, err)
			}
			calls := make([]any, probeCalls)
			for i := range calls {
				calls[i] = map[string]any{"index": i, "id": fmt.Sprintf("probe-%d", i), "type": "function", "function": map[string]string{"name": "probe", "arguments": probeArguments}}
			}
			data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"tool_calls": calls}}}})
			body = "data: " + string(data) + "\n\n" + "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n"
			contentType = "text/event-stream"
		default:
			t.Fatalf("unexpected provider operation: %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {contentType}}}, nil
	})
	var management app.ProviderManagement = provider.Management(transport, nil, sessionruntime.Dependencies())
	models, err := management.ListModels(ctx, "catalog-test")
	if err != nil || len(models) != 1 || models[0].ID != "vendor/model" || requests != 1 {
		t.Fatalf("catalog = %v, %v; requests = %d", models, err, requests)
	}
	if err := management.ProbeCustomTools(ctx, "catalog-test", "vendor/model"); err != nil || requests != 2 {
		t.Fatalf("probe = %v; requests = %d", err, requests)
	}
	for _, args := range []string{"null", "[]", `{"command":"must-not-execute"}`} {
		probeArguments = args
		if err := management.ProbeCustomTools(ctx, "catalog-test", "vendor/model"); err == nil || !strings.Contains(err.Error(), "did not complete the probe tool call") {
			t.Fatalf("probe accepted non-empty object %q: %v", args, err)
		}
	}
	probeArguments = "{}"
	probeCalls = 2
	if err := management.ProbeCustomTools(ctx, "catalog-test", "vendor/model"); err == nil || !strings.Contains(err.Error(), "did not complete the probe tool call") {
		t.Fatalf("probe accepted multiple calls: %v", err)
	}
	probeCalls = 1
	// The probe has no broker, journal or workspace; calls above cannot run effects.
	status = http.StatusForbidden
	if got, err := management.ListModels(ctx, "catalog-test"); got != nil || err == nil || !strings.Contains(err.Error(), "denied authorization (HTTP 403)") || requests != 7 {
		t.Fatalf("rejected catalog = %v, %v; requests = %d", got, err, requests)
	}
	if err := management.ProbeCustomTools(ctx, "missing-endpoint", "vendor/model"); err == nil || requests != 7 {
		t.Fatalf("invalid route fell through: %v; requests = %d", err, requests)
	}
}
