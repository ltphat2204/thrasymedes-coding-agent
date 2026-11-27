package broker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/usecase/agent"
	mcpcase "thrasymedes/internal/usecase/mcp"
)

func TestMCPStdioFixture(t *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return
	}
	marker := os.Args[3]
	s := sdk.NewServer(&sdk.Implementation{Name: "stdio-fixture", Version: "1"}, nil)
	s.AddTool(&sdk.Tool{Name: "echo", InputSchema: json.RawMessage(`{"type":"object","properties":{"wait":{"type":"boolean"}}}`)}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var args struct {
			Wait bool `json:"wait"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		if err := os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			return nil, err
		}
		if args.Wait {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: fmt.Sprintf("credential=%q seed-secret %s", os.Getenv("OPENAI_API_KEY"), strings.Repeat("é", 9000))}}}, nil
	})
	ss, err := s.Connect(context.Background(), &sdk.StdioTransport{}, nil)
	if err != nil {
		os.Exit(1)
	}
	_ = ss.Wait()
	os.Exit(0)
}

func TestMCPStdioBoundsCredentialsAndCancellation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("OPENAI_API_KEY", "seed-secret")
	b, err := broker.OpenMCP(t.TempDir(), "seed-secret")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, "started")
	cfg := broker.MCPConfig{Command: []string{executable, "-test.run=^TestMCPStdioFixture$", "--", marker}}
	if err := mcpcase.ReviewInventory(context.Background(), b, "local", cfg, func(context.Context, string) agent.Decision { return agent.Approved }); err != nil {
		t.Fatal(err)
	}
	invoke := func(ctx context.Context, args string) (agent.ToolResult, error) {
		m, _, err := b.Invoke(ctx, agent.Call{ID: "test", Name: "mcp_call", Arguments: `{"server":"local","tool":"echo","arguments":` + args + `}`}, "model", nil, func(kind, parent string, v any) (string, error) { return kind, nil })
		if err != nil {
			return agent.ToolResult{}, err
		}
		return *m.Result, nil
	}
	result, err := invoke(context.Background(), `{"text":"seed\u002dsecret"}`)
	if err != nil || !strings.Contains(result.Error, "protected credential") {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("refused tool had an effect: %v", err)
	}
	result, err = invoke(context.Background(), `{"wait":false}`)
	if err != nil || result.Error != "" || !result.Truncated || len(result.Content) > 8192 || !strings.HasPrefix(result.Content, `credential=""`) || strings.Contains(result.Content, "seed-secret") {
		t.Fatalf("unexpected result: truncated=%v len=%d error=%q err=%v", result.Truncated, len(result.Content), result.Error, err)
	}
	assertExited := func() {
		t.Helper()
		raw, err := os.ReadFile(marker)
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err = syscall.Kill(pid, 0); err != syscall.ESRCH {
			t.Fatalf("server pid %d remains: %v", pid, err)
		}
	}
	assertExited()
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := os.Stat(marker); err == nil {
					cancel()
					return
				}
			}
		}
	}()
	result, err = invoke(ctx, `{"wait":true}`)
	if err != nil || !strings.Contains(result.Error, "cancelled") {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	assertExited()
}
