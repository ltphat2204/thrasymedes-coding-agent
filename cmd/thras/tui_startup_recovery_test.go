//go:build darwin || linux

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

// Run the unmodified executable with an isolated home and route unexpected
// outbound requests to the same loopback recorder. Browser commands are traps.
func recoveryExecutable(t *testing.T, recorder string) func(...string) func(*exec.Cmd) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "thras")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build production executable: %v\n%s", err, out)
	}
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(bin), name), []byte("#!/bin/sh\n: > \"$HOME/browser-called\"\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return func(args ...string) func(*exec.Cmd) {
		return func(cmd *exec.Cmd) {
			cmd.Path, cmd.Args = bin, append([]string{bin}, args...)
			cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"), "XDG_CONFIG_HOME=", "GIT_CONFIG_GLOBAL=/dev/null",
				"HTTPS_PROXY="+recorder, "HTTP_PROXY="+recorder, "ALL_PROXY="+recorder, "NO_PROXY=", "STARTUP_CUSTOM_KEY="+testKey)
		}
	}
}

func writeRecoveryConfig(t *testing.T, c cliFixture, config string) string {
	t.Helper()
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func recoverySessionID(t *testing.T, c cliFixture) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("wanted one session, got %d: %v", len(entries), err)
	}
	return entries[0].Name()
}

func TestStartupRecoveryProductionPinnedResume(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	launch := recoveryExecutable(t, server.URL)
	original := fmt.Sprintf(startupConfig, "saved", server.URL, "STARTUP_CUSTOM_KEY")
	writeRecoveryConfig(t, c, original)
	p := startTUI(t, c, "", launch("tui", "--auto-write"))
	p.seeFlow("saved-offline-model")
	p.keys("\x04")
	p.restored(0)
	id := recoverySessionID(t, c)
	events, before := c.session(id)
	pin := events[0]["data"].(obj)
	if len(events) != 1 || pin["provider"] != "openai-chat-completions" || pin["endpoint"] != "fixture "+server.URL+"/v1" || pin["account"] != "fixture" || pin["model"] != "saved-offline-model" {
		t.Fatal("unexpected initial pin")
	}
	// Switch the default to a different endpoint, account and model while
	// retaining the original trusted account and endpoint for pinned resume.
	changed := strings.Replace(original, "default_route: saved", "default_route: other", 1)
	changed = strings.Replace(changed, "accounts:", "  other: {kind: openai-chat-completions, base_url: '"+server.URL+"/other/v1'}\naccounts:", 1)
	changed = strings.Replace(changed, "routes:", "  other: {endpoint: other, credential: 'env:OPENAI_API_KEY'}\nroutes:", 1)
	changed += "  other: {account: other, model: other-model}\n"
	path := writeRecoveryConfig(t, c, changed)
	cli := func(args ...string) *exec.Cmd {
		cmd := c.cmd("")
		launch(args...)(cmd)
		return cmd
	}
	out, err := cli("resume", id).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Using custom endpoint: fixture "+server.URL+"/v1 · account: fixture · model: saved-offline-model") {
		t.Fatalf("CLI resume did not report the original pin: %v\n%s", err, out)
	}
	p = startTUI(t, c, "", launch("tui", "--resume", id))
	p.seeFlow("Route: openai-chat-completions · fixture " + server.URL + "/v1 · fixture · saved-offline-model")
	p.see("per-edit approval")
	assertResumeRefused(t, cli("resume", id), "lock session log")
	p.keys("\x04")
	p.restored(0)

	assertResumeRefused(t, cli("resume", "--model", "other-model", id), "model route differs")
	refusedTUIResume(t, cli("tui", "--resume", id, "--endpoint", "other"), "model route differs")
	cmd := cli("tui", "--resume", id)
	cmd.Env = append(cmd.Env, "STARTUP_CUSTOM_KEY=")
	refusedTUIResume(t, cmd, "pinned custom route is unavailable")
	if data, err := os.ReadFile(path); err != nil || string(data) != changed {
		t.Fatal("resume modified the changed default", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	assertResumeRefused(t, cli("resume", id), "pinned custom route is unavailable")
	refusedTUIResume(t, cli("tui", "--resume", id), "pinned custom route is unavailable")
	writeRecoveryConfig(t, c, changed)
	if _, after := c.session(id); after != before || requests.Load() != 0 || recoverySessionID(t, c) != id {
		t.Fatal("resume changed the journal, contacted a provider, or opened another session")
	}
}

func TestStartupRecoveryProductionProviderRejection(t *testing.T) {
	c := newCLI(t)
	var inference, other atomic.Int32
	const canary = "raw-provider-detail-do-not-display"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			other.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		inference.Add(1)
		var body struct{ Model string }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "saved-offline-model" || r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Error("requested turn did not use the saved model and credential")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"error":{"message":%q,"code":"invalid_api_key"}}`, canary)
	}))
	defer server.Close()
	launch := recoveryExecutable(t, server.URL)
	config := fmt.Sprintf(startupConfig, "saved", server.URL, "STARTUP_CUSTOM_KEY")
	path := writeRecoveryConfig(t, c, config)
	p := startTUI(t, c, "", launch())
	p.seeFlow("saved-offline-model")
	id := recoverySessionID(t, c)
	if inference.Load() != 0 || other.Load() != 0 {
		t.Fatal("startup made an unsolicited request")
	}
	p.keys("An explicit offline instruction\r")
	p.see("task.finished: failed")
	p.seeFlow("custom endpoint denied authorization")
	p.seeFlow("Review the failure before submitting a fresh instruction. Use /provider to review the route or /accounts for account actions.")
	p.keys("/provider\r")
	p.seeFlow("Remote authentication, model access and tool compatibility not verified.")
	p.keys("\x1b\x04")
	p.restored(0)
	p.mu.Lock()
	leaked := strings.Contains(p.raw.String(), canary) || strings.Contains(p.raw.String(), testKey)
	p.mu.Unlock()
	if leaked {
		t.Fatal("raw provider detail or credential rendered")
	}
	events, journal := c.session(id)
	if !strings.Contains(journal, "denied authorization") || strings.Contains(journal, canary) || strings.Contains(journal, testKey) {
		t.Fatal("failed attempt lacked a safe journal diagnostic")
	}
	var finished int
	for _, event := range events {
		if event["type"] == "task.finished" {
			finished++
		}
	}
	if finished != 1 || inference.Load() != 1 || other.Load() != 0 || recoverySessionID(t, c) != id {
		t.Fatal("provider rejection triggered another attempt, provider operation, or replacement session")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != config {
		t.Fatal("recovery changed saved default", err)
	}
	if _, err := os.Lstat(filepath.Join(c.home, "browser-called")); !os.IsNotExist(err) {
		t.Fatal("recovery opened a browser", err)
	}
}
