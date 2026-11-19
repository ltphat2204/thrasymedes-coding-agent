package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const poolKeyB = "custom-pool-b-do-not-record"

func poolConfig(base string) string {
	return fmt.Sprintf(`schema: thras.config/v1
model: {default_route: balanced}
providers:
  lab-a: {kind: openai-chat-completions, base_url: %s/a/v1}
  lab-b: {kind: openai-chat-completions, base_url: %s/b/v1}
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
  gateway-b: {endpoint: lab-b, credential: 'env:LAB_B_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
  custom-b: {account: gateway-b, model: vendor/coding-model}
  balanced: {authorized: true, round_robin: [custom-a, custom-b]}
`, base, base)
}

func setPoolConfig(c cliFixture, config string) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.home, ".config", "thras", "config.yaml"), []byte(config), 0600); err != nil {
		c.t.Fatal(err)
	}
}

func poolCommand(c cliFixture, base string, args ...string) *exec.Cmd {
	cmd := customCommand(c, base, args...)
	cmd.Env = append(cmd.Env, "LAB_B_KEY="+poolKeyB, "GORACE=atexit_sleep_ms=0")
	return cmd
}

func poolServer(t *testing.T, infer func(http.ResponseWriter, *http.Request, string)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var member, key string
		switch r.URL.RequestURI() {
		case "/a/v1/chat/completions", "/a/v1/models":
			member, key = "a", customKey
		case "/b/v1/chat/completions", "/b/v1/models":
			member, key = "b", poolKeyB
		default:
			t.Error("unexpected pool HTTP destination")
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("request did not use only the selected endpoint's credential")
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			fmt.Fprint(w, `{"data":[{"id":"vendor/coding-model"}]}`)
			return
		}
		var request struct{ Model string }
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "vendor/coding-model" {
			t.Error("expected an inference request for the assigned model")
		}
		infer(w, r, member)
	}))
	t.Cleanup(server.Close)
	return server
}

func poolReply(w http.ResponseWriter, member string) {
	customChoice(w, obj{"content": "reply from " + member}, nil)
	customChoice(w, obj{}, "stop")
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func TestCustomPoolAssignsNewSessionsAcrossProcesses(t *testing.T) {
	var calls atomic.Int32
	server := poolServer(t, func(w http.ResponseWriter, _ *http.Request, member string) {
		calls.Add(1)
		poolReply(w, member)
	})
	c := customCLI(t, server.URL)
	setPoolConfig(c, poolConfig(server.URL))
	for i, member := range []string{"a", "b", "a"} {
		args := []string{"run"}
		if i != 1 { // Both explicit selection and the configured default share the pool.
			args = append(args, "--model", "balanced")
		}
		out, err := poolCommand(c, server.URL, append(args, "reply")...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "reply from "+member) ||
			!strings.Contains(string(out), "lab-"+member+" "+server.URL+"/"+member+"/v1") ||
			!strings.Contains(string(out), "model: vendor/coding-model") || strings.Contains(string(out), customKey) || strings.Contains(string(out), poolKeyB) {
			t.Fatalf("assignment %d: expected concrete route %s without credentials: %v\n%s", i, member, err, out)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("expected one inference per new session")
	}
	assertNoUnscriptedCustomRequest(t, c)
}

func TestCustomPoolResumeUsesSavedRouteWithoutAnAssignment(t *testing.T) {
	var a, b atomic.Int32
	server := poolServer(t, func(w http.ResponseWriter, _ *http.Request, member string) {
		if member == "a" {
			a.Add(1)
		} else {
			b.Add(1)
		}
		poolReply(w, member)
	})
	c := customCLI(t, server.URL)
	config := poolConfig(server.URL)
	setPoolConfig(c, config)
	start := poolCommand(c, server.URL, "run", "--output", "jsonl", "first")
	id := finishedSession(t, expectExit(t, start, 0), "reply from a")
	// Remove every route alias, including A's member alias and the default's
	// target. Only the saved account, trusted endpoint and concrete model matter.
	withoutAliases, _, _ := strings.Cut(config, "routes:\n")
	setPoolConfig(c, withoutAliases)
	resume := func() *exec.Cmd {
		cmd := poolCommand(c, server.URL, "resume", "--output", "jsonl", id)
		cmd.Stdin = strings.NewReader("follow up\n")
		return cmd
	}
	if got := finishedSession(t, expectExit(t, resume(), 0), "reply from a"); got != id {
		t.Fatalf("resume opened a different session: %s", got)
	}
	for _, drift := range []string{
		strings.Replace(withoutAliases, "/a/v1", "/retargeted/v1", 1),
		strings.Replace(withoutAliases, "gateway-a:", "replacement:", 1),
		strings.Replace(withoutAliases, "lab-a: {kind:", "lab-a: {disabled: true, kind:", 1),
	} {
		setPoolConfig(c, drift)
		out, err := resume().CombinedOutput()
		if err == nil || !strings.Contains(string(out), "pinned custom route is unavailable") || a.Load() != 2 || b.Load() != 0 {
			t.Fatalf("pinned route drift must fail before HTTP: %v\n%s", err, out)
		}
	}
	setPoolConfig(c, config)
	finishedSession(t, expectExit(t, poolCommand(c, server.URL, "run", "--output", "jsonl", "next"), 0), "reply from b")
	assertNoUnscriptedCustomRequest(t, c)
}

func TestCustomPoolRejectsInvalidMembershipBeforeHTTP(t *testing.T) {
	base := poolConfig("http://127.0.0.1:1")
	for _, tc := range []struct {
		name, old, replacement, want string
		shareKey                     bool
	}{
		{"no authorization", "authorized: true, ", "", "requires authorized: true", false},
		{"empty", "[custom-a, custom-b]", "[]", "no eligible routes", false},
		{"ineligible", "[custom-a, custom-b]", "[missing]", "no eligible routes", false},
		{"plan registration", "env:LAB_B_KEY", "chatgpt-plan:active", "cannot include a ChatGPT plan registration", false},
		{"duplicate alias", "[custom-a, custom-b]", "[custom-a, custom-a]", "duplicate member routes", false},
		{"duplicate destination", "/b/v1}", "/a/v1/}", "duplicate endpoint routes", false},
		{"canonical destination", "", "", "duplicate endpoint routes", false},
		{"shared reference", "env:LAB_B_KEY", "env:LAB_A_KEY", "must not share credentials", false},
		{"shared value", "", "", "must not share credentials", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := customCLI(t, "")
			config := strings.Replace(base, tc.old, tc.replacement, 1)
			if tc.name == "canonical destination" {
				config = strings.Replace(config, "http://127.0.0.1:1/a/v1", "https://example.test/v1", 1)
				config = strings.Replace(config, "http://127.0.0.1:1/b/v1", "https://example.test.:0443/v1/", 1)
			}
			setPoolConfig(c, config)
			cmd := poolCommand(c, "", "run", "--model", "balanced", "reply")
			if tc.shareKey {
				cmd.Env = append(cmd.Env, "LAB_B_KEY="+customKey)
			}
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), customKey) || strings.Contains(string(out), poolKeyB) {
				t.Fatalf("expected a redacted setup refusal: %v\n%s", err, out)
			}
			assertNoUnscriptedCustomRequest(t, c)
		})
	}
}

func TestCustomPoolSkipsDisabledAndIncompatibleMembers(t *testing.T) {
	var calls atomic.Int32
	server := poolServer(t, func(w http.ResponseWriter, _ *http.Request, member string) {
		calls.Add(1)
		poolReply(w, member)
	})
	c := customCLI(t, server.URL)
	config := strings.Replace(poolConfig(server.URL), "  custom-a: {account:", "  custom-a: {disabled: true, account:", 1)
	config = strings.Replace(config, "  lab-a:", "  other: {kind: openai-responses}\n  lab-a:", 1)
	config = strings.Replace(config, "  gateway-a:", "  incompatible: {endpoint: other, credential: 'env:LAB_A_KEY'}\n  gateway-a:", 1)
	config = strings.Replace(config, "  balanced:", "  wrong-protocol: {account: incompatible, model: vendor/coding-model}\n  balanced:", 1)
	config = strings.Replace(config, "[custom-a, custom-b]", "[custom-a, wrong-protocol, custom-b]", 1)
	setPoolConfig(c, config)
	for range 2 {
		finishedSession(t, expectExit(t, poolCommand(c, server.URL, "run", "--output", "jsonl", "reply"), 0), "reply from b")
	}
	if calls.Load() != 2 {
		t.Fatal("expected inference only on the eligible member")
	}
	assertNoUnscriptedCustomRequest(t, c)
}

func TestCustomPoolRateLimitWaitsThenFailsOnPinnedRoute(t *testing.T) {
	limited := make(chan time.Time, 1)
	var calls atomic.Int32
	server := poolServer(t, func(w http.ResponseWriter, _ *http.Request, member string) {
		if calls.Add(1) == 1 {
			if member != "a" {
				t.Error("expected A to receive the first assignment")
			}
			w.Header().Set("Retry-After", "1")
			limited <- time.Now()
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		poolReply(w, member)
	})
	c := customCLI(t, server.URL)
	setPoolConfig(c, poolConfig(server.URL))
	out := expectExit(t, poolCommand(c, server.URL, "run", "--output", "jsonl", "limited"), 1)
	select {
	case at := <-limited:
		if elapsed := time.Since(at); elapsed < time.Second || elapsed > 8*time.Second {
			t.Fatalf("expected a bounded Retry-After cooldown, got %s", elapsed)
		}
	default:
		t.Fatalf("did not reach custom inference: %s", out)
	}
	if !strings.Contains(string(out), "rate limit or quota reached") || calls.Load() != 1 {
		t.Fatalf("rate limiting must stop without retry or fallback: %s", out)
	}
	id := records(t, string(out))[0]["session_id"].(string)
	resume := poolCommand(c, server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("try again on the original route\n")
	finishedSession(t, expectExit(t, resume, 0), "reply from a")
	finishedSession(t, expectExit(t, poolCommand(c, server.URL, "run", "--output", "jsonl", "new session"), 0), "reply from b")
	assertNoUnscriptedCustomRequest(t, c)
}
