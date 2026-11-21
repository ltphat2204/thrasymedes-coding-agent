package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestM6GitBoundaryBeforeAnyProposal(t *testing.T) {
	for _, mode := range []string{"direct", "worktree"} {
		t.Run(mode, func(t *testing.T) {
			c, source := worktreeFixture(t)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(c.home, "config"))
			if err := os.WriteFile(filepath.Join(source, "work.txt"), []byte("before\n"), 0600); err != nil {
				t.Fatal(err)
			}
			worktreeGit(t, source, "add", "work.txt")
			worktreeGit(t, source, "commit", "-qm", "baseline")

			var connections atomic.Int32
			mcpServer := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
			mcpServer.AddTool(&sdk.Tool{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{}, nil
			})
			handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return mcpServer }, nil)
			mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				connections.Add(1)
				handler.ServeHTTP(w, r)
			}))
			defer mcp.Close()
			tty, review, wait := startTTYCommand(t, c.cmd("", "mcp", "load", "fixture", "--http", mcp.URL))
			review()
			if _, err := tty.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			wait(0)
			before := connections.Load()
			if before == 0 {
				t.Fatal("review never connected to the MCP fixture")
			}

			provider := toolServer(t, "read_file", []obj{
				requestCheck("check"),
				toolCall("lsp", "lsp_workspace_symbols", `{"query":"value"}`),
				toolCall("mcp", "mcp_call", `{"server":"fixture","tool":"echo","arguments":{}}`),
				toolCall("read", "read_file", `{"path":"work.txt"}`),
				editCall("edit", "work.txt", "after\n"),
			}, func(results obj) {
				for _, id := range []string{"check", "lsp", "mcp"} {
					result, _ := results[id].(obj)
					message, _ := result["error"].(string)
					if !strings.Contains(message, "Git approval boundary") || !strings.Contains(message, "verify independently") {
						t.Errorf("%s: expected actionable refusal, got %v", id, result)
					}
				}
				if read, _ := results["read"].(obj); read["content"] != "before\n" {
					t.Errorf("brokered read failed: %v", read)
				}
			})
			bin, pid := fakeLSP(t, c, "normal")
			cmd := lspTestEnv(configuredCheck(c.cmd(provider.URL, "run", "--workspace", mode, "--enable-lsp", "--output", "jsonl", "Edit work.txt"), projectCheckArgv("pass", "unexpected")...), bin)
			tty, review, waitRun := startTTYRun(t, cmd)
			if shown := review(); !strings.Contains(shown, "work.txt") || strings.Contains(shown, "Run project check") || !strings.Contains(shown, "model-requested project checks, language servers, and MCP calls are unavailable") {
				t.Errorf("expected only edit review, got %q", shown)
			}
			if _, err := tty.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			events := waitRun(0)
			log, _ := c.session(events[len(events)-1]["session_id"].(string))
			workspace := log[0]["data"].(map[string]any)["workspace"].(string)
			if data, err := os.ReadFile(filepath.Join(workspace, "work.txt")); err != nil || string(data) != "after\n" {
				t.Errorf("approved edit failed: %q (%v)", data, err)
			}
			for _, path := range []string{pid, filepath.Join(workspace, "check.marker")} {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("unconfined process marker %s: %v", path, err)
				}
			}
			if got := connections.Load(); got != before {
				t.Errorf("model connected to MCP server: %d additional requests", got-before)
			}
		})
	}
}

func TestM6OrdinaryCheckApprovalCannotOverrideGitBoundary(t *testing.T) {
	c := newCLI(t)
	provider := toolServer(t, "read_file", []obj{requestCheck("check")}, func(results obj) {
		result, _ := results["check"].(obj)
		message, _ := result["error"].(string)
		if !strings.Contains(message, "Git approval boundary") {
			t.Errorf("expected Git boundary refusal, got %v", result)
		}
	})
	cmd := configuredCheck(c.cmd(provider.URL, "run", "--output", "jsonl", "Run the check"), projectCheckArgv("pass", "unexpected")...)
	tty, review, wait := startTTYRun(t, cmd)
	if shown := review(); !strings.Contains(shown, "Run project check") {
		t.Fatalf("expected check review: %q", shown)
	}
	worktreeGit(t, c.workspace, "init", "-q")
	if _, err := tty.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	wait(0)
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("approved unconfined check ran: %v", err)
	}
}
