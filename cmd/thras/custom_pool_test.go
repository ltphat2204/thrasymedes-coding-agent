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
	cmd.Env = append(cmd.Env, "LAB_B_KEY="+poolKeyB)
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
