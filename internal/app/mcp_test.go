package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/mcpadapter"
	"thrasymedes/internal/usecase/agent"
)

func TestStandaloneMCPReviewWithoutTerminal(t *testing.T) {
	ctx := context.Background()
	workspace, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	var connections, effects atomic.Int32
	server := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	for _, name := range []string{"zeta", "alpha"} {
		server.AddTool(&sdk.Tool{Name: name, Description: "review this tool", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			effects.Add(1)
			return &sdk.CallToolResult{}, nil
		})
	}
	stream := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connections.Add(1)
		stream.ServeHTTP(w, r)
	}))
	defer httpServer.Close()
	config := app.MCPConfig{URL: httpServer.URL}
	deps := mcpadapter.Dependencies()
	list := func(want []app.MCPInventory) {
		t.Helper()
		if got, err := app.ListMCP(workspace, "", deps); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("MCP inventory = %v, %v; want %v", got, err, want)
		}
	}
	if err := app.LoadMCP(ctx, workspace, "", "fixture", config, nil, deps); err == nil || connections.Load() != 0 {
		t.Fatalf("no approval callback: err=%v, connections=%d", err, connections.Load())
	}
	var reviews int
	for _, decision := range []agent.Decision{agent.Denied, agent.Approved} {
		err := app.LoadMCP(ctx, workspace, "", "fixture", config, func(_ context.Context, review string) agent.Decision {
			reviews++
			for _, text := range []string{httpServer.URL, `"alpha"`, `"zeta"`, "review this tool"} {
				if !strings.Contains(review, text) {
					t.Errorf("missing %q in review: %s", text, review)
				}
			}
			return decision
		}, deps)
		if decision == agent.Denied {
			if err == nil {
				t.Fatal("inventory load succeeded after denial")
			}
			list([]app.MCPInventory{})
		} else if err != nil {
			t.Fatal(err)
		}
	}
	list([]app.MCPInventory{{Server: "fixture", Tools: []string{"alpha", "zeta"}}})
	if reviews != 2 || effects.Load() != 0 {
		t.Fatalf("reviews=%d effects=%d", reviews, effects.Load())
	}
	if err := app.RevokeMCP(workspace, "", "fixture", deps); err != nil {
		t.Fatal(err)
	}
	list([]app.MCPInventory{})
}
