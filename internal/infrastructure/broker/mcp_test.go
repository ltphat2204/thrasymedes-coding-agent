package broker_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/usecase/agent"
	mcpcase "thrasymedes/internal/usecase/mcp"
)

func TestMCPHTTPReviewedInventory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	root := t.TempDir()
	var effects atomic.Int32
	s := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	add := func(name, description string) {
		s.AddTool(&sdk.Tool{Name: name, Description: description, InputSchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string"}},"additionalProperties":false}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			effects.Add(1)
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "result"}}}, nil
		})
	}
	add("echo", "reviewed")
	add("stable", "unchanged")
	h := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(_ *http.Request) *sdk.Server { return s }, nil))
	defer h.Close()
	open := func(root string) *broker.MCP {
		t.Helper()
		b, err := broker.OpenMCP(root)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := open(root)
	ctx := context.Background()
	cfg := broker.MCPConfig{URL: h.URL}
	approval := func(context.Context, string) agent.Decision { return agent.Approved }
	invoke := func(b *broker.MCP, args string, want bool) {
		t.Helper()
		var started bool
		m, _, err := b.Invoke(ctx, agent.Call{ID: "1", Name: "mcp_call", Arguments: args}, "model", nil, func(kind, parent string, v any) (string, error) {
			if kind == "tool.started" {
				started = true
			}
			return kind, nil
		})
		if err != nil || m.Result == nil || (m.Result.Error == "") != want || started != want {
			t.Fatalf("result=%+v started=%v error=%v", m.Result, started, err)
		}
	}
	echo := `{"server":"test","tool":"echo","arguments":{"text":"ok"}}`
	if err := mcpcase.ReviewInventory(ctx, b, "test", cfg, func(context.Context, string) agent.Decision { return agent.Denied }); err == nil {
		t.Fatal("denial recorded grant")
	}
	invoke(b, echo, false)
	if err := mcpcase.ReviewInventory(ctx, b, "test", cfg, approval); err != nil {
		t.Fatal(err)
	}
	b = open(root)
	invoke(b, echo, true)
	invoke(open(t.TempDir()), echo, false)
	invoke(b, `{"server":"test","tool":"echo","arguments":{"text":1}}`, false)
	invoke(b, `{"server":"test","tool":"missing","arguments":{}}`, false)
	var redirected atomic.Int32
	unexpected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Add(1)
	}))
	defer unexpected.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, unexpected.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	if err := mcpcase.ReviewInventory(ctx, b, "test", broker.MCPConfig{URL: redirect.URL}, approval); err == nil || redirected.Load() != 0 {
		t.Fatalf("redirect escaped the authorized endpoint: hits=%d err=%v", redirected.Load(), err)
	}
	// A failed replacement never changes the previously approved endpoint.
	invoke(b, echo, true)
	add("echo", "changed")
	add("new", "not reviewed")
	invoke(b, echo, false)
	invoke(b, `{"server":"test","tool":"new","arguments":{"text":"ok"}}`, false)
	invoke(b, `{"server":"test","tool":"stable","arguments":{"text":"ok"}}`, true)
	if err := b.Revoke("test"); err != nil {
		t.Fatal(err)
	}
	invoke(b, echo, false)
	if effects.Load() != 3 {
		t.Fatalf("effects=%d", effects.Load())
	}
}
