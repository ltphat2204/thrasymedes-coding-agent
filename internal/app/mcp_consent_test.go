package app_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/mcpadapter"
	"thrasymedes/internal/usecase/agent"
)

func TestMCPAPICancelledReplacementKeepsReviewedConnection(t *testing.T) {
	workspace, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	var originalEffects, replacementEffects atomic.Int32
	serve := func(name string, effects *atomic.Int32) *httptest.Server {
		t.Helper()
		server := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
		server.AddTool(&sdk.Tool{Name: name, Description: "exact reviewed definition", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			effects.Add(1)
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "original endpoint result"}}}, nil
		})
		httpServer := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil))
		t.Cleanup(httpServer.Close)
		return httpServer
	}
	original := serve("original", &originalEffects)
	replacement := serve("replacement", &replacementEffects)
	deps := mcpadapter.Dependencies()
	if err := app.LoadMCP(t.Context(), workspace, "", "fixture", app.MCPConfig{URL: original.URL}, func(_ context.Context, review string) agent.Decision {
		if !strings.Contains(review, original.URL) || !strings.Contains(review, `"original"`) || !strings.Contains(review, "without further prompts") {
			t.Fatalf("approval omitted exact connection/inventory policy: %s", review)
		}
		return agent.Approved
	}, deps); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := app.LoadMCP(ctx, workspace, "", "fixture", app.MCPConfig{URL: replacement.URL}, func(_ context.Context, review string) agent.Decision {
		if !strings.Contains(review, replacement.URL) || !strings.Contains(review, `"replacement"`) {
			t.Fatalf("replacement not reviewed exactly: %s", review)
		}
		cancel()
		return agent.Approved
	}, deps); err == nil {
		t.Fatal("approval saved a replacement after cancellation")
	}
	rows, err := app.ListMCP(workspace, "", deps)
	if err != nil || len(rows) != 1 || len(rows[0].Tools) != 1 || rows[0].Tools[0] != "original" {
		t.Fatalf("cancelled replacement changed grant: %+v, %v", rows, err)
	}
	// Prove the old reviewed endpoint still authorizes real effects through the
	// shared session/broker path, with no additional per-call approval callback.
	var requests int
	s, err := app.Open(t.Context(), app.Config{Dependencies: sessionDependencies(), Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted-no-network", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests == 1 {
			return response(completed(`[{"type":"function_call","id":"fc_mcp","call_id":"mcp","name":"mcp_call","arguments":"{\"server\":\"fixture\",\"tool\":\"original\",\"arguments\":{}}","status":"completed"}]`)), nil
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(body), "original endpoint result") {
			t.Fatalf("reviewed endpoint did not execute: %s, %v", body, err)
		}
		return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}]`)), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, out, err := s.Turn(t.Context(), "Use the reviewed MCP tool", nil, nil)
	if err != nil || out.Status != "completed" || requests != 2 || originalEffects.Load() != 1 || replacementEffects.Load() != 0 {
		t.Fatalf("out=%+v err=%v requests=%d original=%d replacement=%d", out, err, requests, originalEffects.Load(), replacementEffects.Load())
	}
}
