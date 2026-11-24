package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestM5MCPCLIReviewListRevoke(t *testing.T) {
	c := newCLI(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(c.home, "config"))
	var connects, effects atomic.Int32
	s := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	define := func(description string) {
		s.AddTool(&sdk.Tool{Name: "echo", Description: description, InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			effects.Add(1)
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "fixture outcome"}}}, nil
		})
	}
	define("review this definition")
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return s }, nil)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects.Add(1)
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("MCP received ambient authentication")
		}
		handler.ServeHTTP(w, r)
	}))
	defer h.Close()
	if raw, err := c.cmd("", "mcp", "load", "fixture", "--http", h.URL).CombinedOutput(); err == nil || !strings.Contains(string(raw), "interactive") {
		t.Fatalf("noninteractive load: %s, %v", raw, err)
	}
	if connects.Load() != 0 {
		t.Fatalf("noninteractive load connected")
	}
	for _, decision := range []string{"no", "yes"} {
		tty, review, wait := startTTYCommand(t, c.cmd("", "mcp", "load", "fixture", "--http", h.URL))
		shown := review()
		for _, want := range []string{h.URL, "review this definition", "inputSchema", "echo"} {
			if !strings.Contains(shown, want) {
				t.Fatalf("missing %q in review: %q", want, shown)
			}
		}
		if _, err := tty.WriteString(decision + "\n"); err != nil {
			t.Fatal(err)
		}
		wantExit := 0
		if decision == "no" {
			wantExit = 1
		}
		wait(wantExit)
		got, err := c.cmd("", "mcp", "list").CombinedOutput()
		if err != nil || (strings.Contains(string(got), `"echo"`) != (decision == "yes")) {
			t.Fatalf("list after %q: %s, %v", decision, got, err)
		}
	}
	if effects.Load() != 0 {
		t.Fatal("discovery called a tool")
	}
	// Fresh scripted provider sessions consume the same approval without a TTY.
	call := toolCall("mcp-effect", "mcp_call", `{"server":"fixture","tool":"echo","arguments":{}}`)
	for _, allowed := range []bool{true, true, false} {
		if !allowed {
			define("changed definition")
		}
		provider := toolServer(t, "mcp_call", []obj{call}, func(results obj) {
			result, _ := results["mcp-effect"].(obj)
			if allowed && result["content"] != "fixture outcome" || !allowed && result["error"] != "MCP tool changed or is missing; review the server again" {
				t.Errorf("allowed=%v, result=%v", allowed, result)
			}
		})
		got, err := c.cmd(provider.URL, "run", "--non-interactive", "Use the reviewed tool").CombinedOutput()
		if err != nil {
			t.Fatalf("scripted MCP run: %s, %v", got, err)
		}
	}
	if got, err := c.cmd("", "mcp", "revoke", "fixture").CombinedOutput(); err != nil {
		t.Fatalf("revoke: %s, %v", got, err)
	}
	if got, err := c.cmd("", "mcp", "list").CombinedOutput(); err != nil || strings.TrimSpace(string(got)) != "[]" {
		t.Fatalf("list after revoke: %s, %v", got, err)
	}
	if effects.Load() != 2 {
		t.Fatalf("tool effects=%d, want 2", effects.Load())
	}
}
