package main

import (
	"crypto/sha256"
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

func poolConfig(base string) string {
	return fmt.Sprintf(`schema: thras.config/v1
model: {default_route: balanced}
providers:
  lab-a: {kind: openai-chat-completions, base_url: %s/a/v1}
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
  balanced: {authorized: true, round_robin: [custom-a]}
`, base)
}

func setPoolConfig(c cliFixture, config string) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.home, ".config", "thras", "config.yaml"), []byte(config), 0600); err != nil {
		c.t.Fatal(err)
	}
}

func TestLegacyRoundRobinRouteFailsBeforeNetworkOrCursorWrites(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	setPoolConfig(c, poolConfig(server.URL))
	cursorDir := filepath.Join(c.home, "state", "thras", "sessions")
	if err := os.MkdirAll(cursorDir, 0700); err != nil {
		t.Fatal(err)
	}
	cursor := filepath.Join(cursorDir, fmt.Sprintf("pool-%x.cursor", sha256.Sum256([]byte("balanced"))))
	const oldCursor = "legacy-cursor-must-remain-untouched"
	if err := os.WriteFile(cursor, []byte(oldCursor), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"run", "--model", "balanced", "reply"}, {"run", "reply"}} {
		out, err := poolCommand(c, server.URL, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "round_robin routes are no longer supported") || !strings.Contains(string(out), "select a direct provider or endpoint and model") {
			t.Fatalf("legacy route was not rejected with migration guidance: %v\n%s", err, out)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("legacy pool triggered %d network requests", requests.Load())
	}
	got, err := os.ReadFile(cursor)
	if err != nil || string(got) != oldCursor {
		t.Fatalf("legacy cursor was changed: %q (%v)", got, err)
	}
}

func poolCommand(c cliFixture, base string, args ...string) *exec.Cmd {
	return customCommand(c, base, args...)
}

func TestFormerPoolMemberRouteResumesAfterPoolDefinitionIsRemoved(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/a/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Errorf("unexpected pinned custom route request: %s", r.URL)
		}
		requests.Add(1)
		customChoice(w, obj{"content": "pinned reply"}, nil)
		customChoice(w, obj{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	config := poolConfig(server.URL)
	setPoolConfig(c, config)
	// Former pool sessions persisted the same concrete member route identity as
	// a direct route, so selecting that member creates the compatible old header.
	started := poolCommand(c, server.URL, "run", "--model", "custom-a", "--output", "jsonl", "first turn")
	id := finishedSession(t, expectExit(t, started, 0), "pinned reply")
	withoutRoutes, _, _ := strings.Cut(config, "routes:\n")
	setPoolConfig(c, withoutRoutes)
	resume := poolCommand(c, server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("continue on original endpoint\n")
	if got := finishedSession(t, expectExit(t, resume, 0), "pinned reply"); got != id || requests.Load() != 2 {
		t.Fatalf("removed pool definition changed or blocked the pinned session: %s requests=%d", got, requests.Load())
	}
}
