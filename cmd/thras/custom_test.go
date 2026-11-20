package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const customKey = "custom-scripted-do-not-record"

// Allow only explicitly scripted loopback origins over HTTP, including when a
// test exercises multiple endpoints. Refuse the real OpenAI API.
func TestCustomCLIProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[1] != "-test.run=^TestCustomCLIProcess$" || os.Args[2] != "--" {
		return
	}
	os.Exit(entrypoint(os.Args[3:], os.Stdout, os.Stderr, customLoopbackTransport(os.Getenv("THRAS_TEST_SERVER"))))
}

type customLoopbackTransport string

func (s customLoopbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	origin := req.URL.Scheme + "://" + req.URL.Host
	ip, _ := netip.ParseAddr(req.URL.Hostname())
	if req.URL.Scheme != "http" || !ip.IsLoopback() || !slices.Contains(strings.Split(string(s), ","), origin) {
		if log := os.Getenv("THRAS_TEST_UNSCRIPTED_LOG"); log != "" {
			_ = os.WriteFile(log, []byte("unexpected HTTP request\n"), 0600)
		}
		return nil, fmt.Errorf("test refuses a non-scripted provider request")
	}
	return http.DefaultTransport.RoundTrip(req)
}

func customConfig(endpoint string) string {
	return fmt.Sprintf(`schema: thras.config/v1
providers:
  lab-a:
    kind: openai-chat-completions
    base_url: %s/custom/v1
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
`, endpoint)
}

func customCLI(t *testing.T, endpoint string) cliFixture {
	t.Helper()
	c := newCLI(t)
	path := filepath.Join(c.home, ".config", "thras")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "config.yaml"), []byte(customConfig(endpoint)), 0600); err != nil {
		t.Fatal(err)
	}
	return c
}

func customCommand(c cliFixture, endpoint string, args ...string) *exec.Cmd {
	cmd := c.cmd(endpoint, args...)
	cmd.Args[1] = "-test.run=^TestCustomCLIProcess$"
	cmd.Env = append(cmd.Env, "LAB_A_KEY="+customKey, "THRAS_TEST_UNSCRIPTED_LOG="+filepath.Join(c.home, "unscripted-request"))
	return cmd
}

func TestMalformedAmbientCustomConfigKeepsLegacyDefaultButNeverFallsBackFromSelectedRoute(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer(w, "legacy reply", nil)
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	writeConfig := func(config string) {
		if err := os.WriteFile(filepath.Join(c.home, ".config", "thras", "config.yaml"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeConfig("malformed: [")
	if out, err := c.cmd(server.URL, "run", "hello").CombinedOutput(); err != nil || !strings.Contains(string(out), "legacy reply") {
		t.Fatalf("ambient malformed config blocked the default API-key route: %v\n%s", err, out)
	}
	if out, err := c.cmd(server.URL, "run", "--model", "custom-a", "hello").CombinedOutput(); err == nil || requests.Load() != 1 {
		t.Fatalf("explicit selection must not fall back: %v\n%s", err, out)
	}
	writeConfig("schema: thras.config/v1\nmodel: {default_route: missing}\n")
	if out, err := c.cmd(server.URL, "run", "hello").CombinedOutput(); err == nil || requests.Load() != 1 {
		t.Fatalf("configured default must not fall back: %v\n%s", err, out)
	}
	if out, err := c.cmd(server.URL, "run", "--provider", "openai", "hello").CombinedOutput(); err != nil || requests.Load() != 2 {
		t.Fatalf("explicit OpenAI override did not bypass custom config: %v\n%s", err, out)
	}
}

func TestDirectCustomRouteRequiresDistinctCredentialsAcrossOrigins(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		customChoice(w, obj{"content": "hello"}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	for _, tc := range []struct {
		name, ref, value string
		reject           bool
	}{
		{"same reference", "LAB_A_KEY", "", true},
		{"same value", "LAB_B_KEY", customKey, true},
		{"unavailable unrelated credential", "LAB_B_KEY", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := customCLI(t, server.URL)
			config := strings.Replace(customConfig(server.URL), "accounts:\n", "  lab-b: {kind: openai-chat-completions, base_url: 'https://elsewhere.invalid/v1'}\naccounts:\n  gateway-b: {endpoint: lab-b, credential: 'env:"+tc.ref+"'}\n", 1)
			if err := os.WriteFile(filepath.Join(c.home, ".config", "thras", "config.yaml"), []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			before := requests.Load()
			cmd := customCommand(c, server.URL, "run", "--model", "custom-a", "hello")
			cmd.Env = append(cmd.Env, "LAB_B_KEY="+tc.value)
			out, err := cmd.CombinedOutput()
			if tc.reject {
				if err == nil || requests.Load() != before || !strings.Contains(string(out), "must not share credentials") || strings.Contains(string(out), customKey) {
					t.Fatalf("shared credential reached inference: %v\n%s", err, out)
				}
			} else if err != nil || requests.Load() != before+1 {
				t.Fatalf("unavailable unrelated account blocked route: %v\n%s", err, out)
			}
		})
	}
}

func TestWorkspaceControlledHomeLinkCannotAuthorizeCredentialDestination(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"lab/model"}]}`)
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	link := filepath.Join(c.workspace, "home-link")
	if err := os.Symlink(c.home, link); err != nil {
		t.Fatal(err)
	}
	cmd := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a")
	cmd.Env = append(cmd.Env, "HOME="+link, "XDG_STATE_HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err == nil || requests.Load() != 0 || !strings.Contains(string(out), "trusted user config") || strings.Contains(string(out), link) {
		t.Fatalf("workspace-controlled HOME alias authorized a credential destination: %v\n%s", err, out)
	}
}

func TestCustomConfigInsideWorkspaceCannotAuthorizeCredentialDestination(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"lab/model"}]}`)
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	c.workspace = c.home
	cmd := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a")
	cmd.Env = append(cmd.Env, "XDG_STATE_HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err == nil || requests.Load() != 0 || !strings.Contains(string(out), "trusted user config") || strings.Contains(string(out), c.home) {
		t.Fatalf("workspace must not authorize a credential destination: %s", out)
	}
}

func TestCustomToolProbeTargetsOneExplicitModelWithoutExecutingTheCall(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Error("probe targeted the wrong custom endpoint or credential")
		}
		var request struct {
			Model    string
			Tools    []obj
			Messages []obj
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "vendor/probe-model" || len(request.Tools) != 1 || len(request.Messages) != 2 {
			t.Errorf("expected a synthetic probe for the explicit model: %+v", request)
		}
		if requests.Add(1) == 1 {
			customChoice(w, obj{"tool_calls": []obj{{"index": 0, "id": "probe-call", "type": "function", "function": obj{"name": "probe", "arguments": "{}"}}}}, nil)
			customChoice(w, obj{}, "tool_calls")
		} else {
			customChoice(w, obj{"content": "cannot call tools"}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	for i := int32(1); i <= 2; i++ {
		out, err := customCommand(c, server.URL, "models", "probe", "--endpoint", "lab-a", "--model", "vendor/probe-model").CombinedOutput()
		if requests.Load() != i || (i == 1 && (err != nil || !strings.Contains(string(out), "no tool was executed"))) ||
			(i == 2 && (err == nil || !strings.Contains(string(out), "did not complete the probe tool call"))) {
			t.Fatalf("unexpected probe %d: %v\n%s", i, err, out)
		}
	}
}

func TestCustomCatalogUsesFreshEndpointModels(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/custom/v1/models" || r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Error("catalog did not use only the configured endpoint's models API and credential")
		}
		fmt.Fprintf(w, `{"data":[{"id":"lab/model-%d"}]}`, requests.Add(1))
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	for i := 1; i <= 2; i++ {
		out, err := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a").CombinedOutput()
		if err != nil || string(out) != fmt.Sprintf("lab/model-%d\n", i) {
			t.Fatalf("catalog list %d: %v\n%s", i, err, out)
		}
	}
}

func customEvent(w http.ResponseWriter, event obj) {
	w.Header().Set("Content-Type", "text/event-stream")
	data, _ := json.Marshal(event)
	fmt.Fprintf(w, "data: %s\n\n", data)
	w.(http.Flusher).Flush()
}

func customChoice(w http.ResponseWriter, delta obj, finish any) {
	customEvent(w, obj{"choices": []obj{{"index": 0, "delta": delta, "finish_reason": finish}}})
}

func TestCustomSelectedModelRunsWithoutCatalog(t *testing.T) {
	var inference atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Error("wrong custom credential")
		}
		switch {
		case r.Method == http.MethodGet && r.URL.RequestURI() == "/custom/v1/models":
			http.Error(w, customKey, http.StatusNotImplemented)
		case r.Method == http.MethodPost && r.URL.RequestURI() == "/custom/v1/chat/completions":
			inference.Add(1)
			var request struct {
				Model    string
				Stream   bool
				Messages []obj
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "vendor/coding-model" || !request.Stream ||
				len(request.Messages) != 2 || request.Messages[0]["role"] != "system" || request.Messages[1]["role"] != "user" ||
				request.Messages[1]["content"] != "reply to [REDACTED]" {
				t.Error("wrong destination request or prompt redaction")
			}
			customChoice(w, obj{"role": "assistant", "content": "hello custom-scripted-"}, nil)
			customChoice(w, obj{"content": "do-not-record"}, nil)
			customChoice(w, obj{}, "stop")
			customEvent(w, obj{"choices": []obj{}, "usage": obj{"prompt_tokens": 7, "completion_tokens": 2, "total_tokens": 9,
				"prompt_tokens_details": obj{"cached_tokens": 0}}})
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			t.Error("unexpected custom endpoint request")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	listing, err := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a").CombinedOutput()
	if err == nil || !strings.Contains(string(listing), "does not support model listing") || strings.Contains(string(listing), customKey) || inference.Load() != 0 {
		t.Fatalf("listing should fail explicitly without inference or secret disclosure: %v\n%s", err, listing)
	}
	var stderr strings.Builder
	cmd := customCommand(c, server.URL, "run", "--endpoint", "lab-a", "--model", "vendor/coding-model", "--output", "jsonl", "reply to "+customKey)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || inference.Load() != 1 || strings.Contains(string(out)+stderr.String(), customKey) {
		t.Fatalf("expected one successful custom inference and no disclosure: %v\n%s\n%s", err, stderr.String(), out)
	}
	events := records(t, string(out))
	finished := events[len(events)-1]["data"].(obj)
	if finished["status"] != "completed" || finished["text"] != "hello [REDACTED]" || !strings.Contains(stderr.String(), server.URL+"/custom/v1") ||
		!strings.Contains(stderr.String(), "vendor/coding-model") {
		t.Fatalf("stream reply or concrete route not shown: %s\n%s", stderr.String(), out)
	}
	var usage obj
	for _, event := range events {
		if event["type"] == "model.response" {
			usage, _ = event["data"].(obj)["usage"].(obj)
		}
	}
	if usage["input_tokens"] != float64(7) || usage["cached_tokens"] != float64(0) || usage["reasoning_tokens"] != nil {
		t.Fatalf("unexpected usage: %v", usage)
	}
	trace, raw := c.session(events[0]["session_id"].(string))
	pinned := trace[0]["data"].(obj)
	if pinned["provider"] != "openai-chat-completions" || pinned["account"] != "gateway-a" || pinned["model"] != "vendor/coding-model" ||
		!strings.Contains(fmt.Sprint(pinned["endpoint"]), server.URL+"/custom/v1") || strings.Contains(raw, customKey) {
		t.Fatalf("session did not pin the actual custom route or exposed credential material: %v", pinned)
	}
}

func TestChatSelectsExplicitCustomEndpointAndModel(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Model string }
		if r.URL.Path != "/custom/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+customKey || json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "vendor/chat-model" {
			t.Error("chat did not use the explicitly selected custom route and model")
		}
		requests.Add(1)
		customChoice(w, obj{"content": "custom chat reply"}, nil)
		customChoice(w, obj{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	cmd := customCommand(c, server.URL, "chat", "--endpoint", "lab-a", "--model", "vendor/chat-model", "--output", "jsonl")
	cmd.Stdin = strings.NewReader("hello\n")
	out, err := cmd.CombinedOutput()
	if err != nil || requests.Load() != 1 || !strings.Contains(string(out), "custom chat reply") || !strings.Contains(string(out), "vendor/chat-model") {
		t.Fatalf("chat did not stay on its explicit endpoint/model: %v\n%s", err, out)
	}
}

func TestCustomEndpointFailuresNeverReroute(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		status     int
		list       bool
	}{
		{"catalog redirect", "redirect refused", http.StatusTemporaryRedirect, true},
		{"inference redirect", "redirect refused", http.StatusTemporaryRedirect, false},
		{"unavailable", "custom endpoint is unavailable", http.StatusServiceUnavailable, false},
		{"invalid model", "custom model not found or unavailable", http.StatusBadRequest, false},
		{"authorization", "check the configured credential and model access", http.StatusUnauthorized, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				path := "/custom/v1/chat/completions"
				if tc.list {
					path = "/custom/v1/models"
				}
				if r.URL.RequestURI() != path || r.Header.Get("Authorization") != "Bearer "+customKey {
					t.Error("custom request hit an unexpected target or sent the wrong credential")
				}
				if tc.status == http.StatusTemporaryRedirect {
					// Same origin redirects normally forward Authorization; none may be followed.
					w.Header().Set("Location", "/must-not-follow")
				}
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"error":{"code":"model_not_found","message":%q}}`, customKey)
			}))
			defer server.Close()
			c := customCLI(t, server.URL)
			args := []string{"run", "--model", "custom-a", "hello"}
			if tc.list {
				args = []string{"models", "list", "--endpoint", "lab-a"}
			}
			out, err := customCommand(c, server.URL, args...).CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), customKey) || requests.Load() != 1 {
				t.Fatalf("expected only the configured origin to receive one request and a redacted failure: %v\n%s", err, out)
			}
			assertNoUnscriptedCustomRequest(t, c)
		})
	}
}

func assertNoUnscriptedCustomRequest(t *testing.T, c cliFixture) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(c.home, "unscripted-request")); !os.IsNotExist(err) {
		t.Fatalf("CLI attempted another provider destination or could not inspect transport evidence: %v", err)
	}
}

func TestCustomFinishWithoutTerminalEventFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		customChoice(w, obj{"content": "partial response"}, nil)
		customChoice(w, obj{}, "stop")
		// Clean HTTP EOF is not equivalent to receiving the Chat terminal event.
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	out, err := customCommand(c, server.URL, "run", "--model", "custom-a", "reply").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "ended without a complete response") || strings.Contains(string(out), "[completed;") {
		t.Fatalf("expected incomplete stream to fail: %v\n%s", err, out)
	}
	assertNoUnscriptedCustomRequest(t, c)
}

func TestCustomOriginAndCredentialMustBeExplicitlyTrusted(t *testing.T) {
	for _, tc := range []struct {
		name, base, want string
		configure        func(cliFixture, string)
		overrideEnv      []string
	}{
		{"public HTTP", "http://custom.example", "requires a trusted HTTPS or numeric loopback HTTP", nil, nil},
		{"URL with userinfo", "https://" + customKey + "@example.test", "requires a trusted HTTPS or numeric loopback HTTP", nil, nil},
		{"missing own credential", "http://127.0.0.1:1", "custom credential is missing", nil, []string{"LAB_A_KEY="}},
		{"project cannot authorize the origin", "http://127.0.0.1:1", "no enabled custom account configured", func(c cliFixture, base string) {
			if err := os.Remove(filepath.Join(c.home, ".config", "thras", "config.yaml")); err != nil {
				c.t.Fatal(err)
			}
			c.file(".thras/config.yaml", customConfig(base))
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := customCLI(t, tc.base)
			if tc.configure != nil {
				tc.configure(c, tc.base)
			}
			cmd := customCommand(c, "", "models", "list", "--endpoint", "lab-a")
			cmd.Env = slices.Concat(cmd.Env, tc.overrideEnv)
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), customKey) {
				t.Fatalf("expected an actionable, redacted trust error before HTTP: %v\n%s", err, out)
			}
			assertNoUnscriptedCustomRequest(t, c)
		})
	}
}
