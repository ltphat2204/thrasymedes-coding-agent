package main

// Test-only external-process seam. No test dispatcher or transport hook is
// compiled into the retained candidate. Its supported custom route talks to a
// loopback-only scripted Chat Completions provider; no account action is needed.
import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type pinnedFixture struct {
	server *httptest.Server
	target atomic.Value
}

var pinnedFixtures sync.Map // isolated HOME -> stable route across resume

func configurePinnedArtifact(t *testing.T, cmd *exec.Cmd, server string, args []string) {
	t.Helper()
	path, want := os.Getenv("M9_PREFLIGHT_BINARY"), os.Getenv("M9_PREFLIGHT_SHA256")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%x", sha256.Sum256(data))
	if !filepath.IsAbs(path) || len(want) != 64 || got != want {
		t.Fatalf("artifact SHA-256 mismatch: %s got %s want %s", path, got, want)
	}
	var env []string
	var home string
	for _, entry := range cmd.Env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "HOME", "XDG_STATE_HOME", "PATH", "TMPDIR", "LANG", "LC_ALL", "THRAS_PROJECT_CHECK":
			env = append(env, entry)
		}
		if name == "HOME" {
			home = value
		}
	}
	fixture := pinnedProvider(t, home, server)
	configDir := filepath.Join(home, ".config", "thras")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf("schema: thras.config/v1\nmodel: {default_route: m9-offline}\nproviders:\n  m9-loopback: {kind: openai-chat-completions, base_url: '%s/v1'}\naccounts:\n  m9-fixture: {endpoint: m9-loopback, credential: 'env:M9_OFFLINE_KEY'}\nroutes:\n  m9-offline: {account: m9-fixture, model: fixture-model}\n", fixture.server.URL)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	// startTUI's ordinary OpenAI invocation is explicitly selected onto the
	// declared offline route. No provider fallback or live credentials exist.
	args = append([]string(nil), args...)
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--provider" && args[i+1] == "openai" {
			args[i], args[i+1] = "--model", "m9-offline"
		}
	}
	t.Logf("production executable: %s sha256=%s argv=%q profile=m9-offline", path, got, args)
	cmd.Path, cmd.Args = path, append([]string{path}, args...)
	// Ambient credentials/config/proxies are not inherited. A dead proxy
	// refuses non-loopback HTTP(S); Go sends numeric loopback directly.
	cmd.Env = append(env, "XDG_CONFIG_HOME="+filepath.Join(home, "config"), "M9_OFFLINE_KEY="+testKey, "HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1", "ALL_PROXY=", "NO_PROXY=")
}

func pinnedProvider(t *testing.T, home, target string) *pinnedFixture {
	t.Helper()
	if target != "" {
		u, err := url.Parse(target)
		if err != nil || u.Scheme != "http" || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() {
			t.Fatalf("preflight requires a loopback fixture: %q", target)
		}
	}
	value, exists := pinnedFixtures.Load(home)
	var fixture *pinnedFixture
	if exists {
		fixture = value.(*pinnedFixture)
	} else {
		fixture = &pinnedFixture{}
		fixture.target.Store("")
		transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
		fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target := fixture.target.Load().(string)
			if target == "" {
				t.Error("unexpected provider request")
				http.Error(w, "offline provider absent", 403)
				return
			}
			req, err := http.NewRequestWithContext(r.Context(), r.Method, target+r.URL.RequestURI(), r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			req.Header = r.Header.Clone()
			res, err := transport.RoundTrip(req)
			if err != nil {
				http.Error(w, "fixture disconnected", 502)
				return
			}
			defer res.Body.Close()
			for k, v := range res.Header {
				w.Header()[k] = v
			}
			w.WriteHeader(res.StatusCode)
			buf := make([]byte, 4096)
			for {
				n, err := res.Body.Read(buf)
				if n > 0 {
					_, _ = w.Write(buf[:n])
					w.(http.Flusher).Flush()
				}
				if err != nil {
					return
				}
			}
		}))
		pinnedFixtures.Store(home, fixture)
		t.Cleanup(func() { fixture.server.Close(); transport.CloseIdleConnections(); pinnedFixtures.Delete(home) })
	}
	if target != "" {
		fixture.target.Store(target)
	}
	return fixture
}

// Existing deterministic scripts speak Responses. Adapt only their external
// wire fixtures, never app/broker behavior or the workspace assertions.
func pinnedFixtureRequest(t *testing.T, body []byte) string {
	t.Helper()
	var chat struct {
		Messages []struct {
			Role, Content string
			ToolCallID    string `json:"tool_call_id"`
			ToolCalls     []struct {
				ID       string
				Function struct{ Name, Arguments string }
			} `json:"tool_calls"`
		}
		Tools []struct{ Function obj }
	}
	if err := json.Unmarshal(body, &chat); err != nil {
		t.Fatal(err)
	}
	var input, tools []obj
	for _, m := range chat.Messages {
		if m.Role == "tool" {
			input = append(input, obj{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
		} else {
			input = append(input, obj{"role": m.Role, "content": m.Content})
			for _, c := range m.ToolCalls {
				input = append(input, obj{"type": "function_call", "call_id": c.ID, "name": c.Function.Name, "arguments": c.Function.Arguments})
			}
		}
	}
	for _, tool := range chat.Tools {
		tools = append(tools, tool.Function)
	}
	data, err := json.Marshal(obj{"input": input, "tools": tools})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func pinnedFixtureEvent(w http.ResponseWriter, kind string, fields obj) {
	switch kind {
	case "response.output_text.delta":
		customChoice(w, obj{"content": fields["delta"]}, nil)
	case "response.completed":
		response := fields["response"].(obj)
		calls := []obj{}
		for _, item := range response["output"].([]obj) {
			if item["type"] == "function_call" {
				calls = append(calls, obj{"index": len(calls), "id": item["call_id"], "type": "function", "function": obj{"name": item["name"], "arguments": item["arguments"]}})
			}
		}
		finish := "stop"
		if len(calls) > 0 {
			customChoice(w, obj{"tool_calls": calls}, nil)
			finish = "tool_calls"
		}
		customChoice(w, obj{}, finish)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	default:
		panic("unsupported offline fixture event: " + kind)
	}
}
