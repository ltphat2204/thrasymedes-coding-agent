//go:build darwin || linux

package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func providerTUIArgs(args ...string) func(*exec.Cmd) {
	return func(cmd *exec.Cmd) {
		cmd.Args = append(cmd.Args[:3], args...)
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
	}
}

func activeProviderAccount(t *testing.T, c cliFixture, server string) string {
	t.Helper()
	out := expectExit(t, c.chatGPT(server, "", "", "accounts", "list", "openai"), 0)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "active") {
			return strings.Fields(line)[0]
		}
	}
	t.Fatalf("no active fixture account: %s", out)
	return ""
}

func TestTUIProviderDistinguishesActiveAccountFromPinnedWithoutNetworkOrSecrets(t *testing.T) {
	c := newCLI(t)
	var operations atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		operations.Add(1)
		t.Error("opening provider view must not fetch catalog or infer")
		planReply(w)
	})
	loginPlan(t, c, server.URL)
	pinned := activeProviderAccount(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "chatgpt", "--model", "pinned-plan-model", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	other := planServer(t, "different-subject", func(w http.ResponseWriter, r *http.Request) {
		operations.Add(1)
		t.Error("provider view contacted second account")
		planReply(w)
	})
	out := expectExit(t, c.chatGPT(other.URL, "", "", "accounts", "login", "openai", "--new"), 0)
	var second string
	for _, field := range strings.Fields(string(out)) {
		if len(field) == 64 {
			second = field
			break
		}
	}
	expectExit(t, c.chatGPT(other.URL, "", "", "accounts", "use", "openai", "--account", second), 0)
	active := activeProviderAccount(t, c, other.URL)
	if pinned == active {
		t.Fatal("fixture did not change active identity")
	}
	p.keys("/provider\r")
	p.see("Provider route")
	p.seeFlow("Active saved ChatGPT account: " + active)
	p.seeFlow("Pinned session account: " + pinned)
	p.see("pinned-plan-model")
	p.see("https://api.openai.com/v1")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	p.keys("\x04")
	p.restored(0)
	// Refuse before catalog, refresh or inference; ambient API key is not a fallback.
	refusedTUIResume(t, c.chatGPT(other.URL, "", "ambient-private-api-key", "tui", "--resume", id), "different ChatGPT account")
	if _, after := c.session(id); after != before {
		t.Fatal("mismatched resume changed pinned evidence")
	}
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	for _, secret := range []string{planAccess, planRefresh, "Bearer ", "id_token", "credential_fingerprint"} {
		if strings.Contains(raw, secret) {
			t.Errorf("provider view leaked %q", secret)
		}
	}
	if operations.Load() != 0 {
		t.Fatal("read-only provider view performed remote operations")
	}
}

func TestTUIProviderSelectionCreatesPinnedSessionWithoutInheritingAutoWrite(t *testing.T) {
	c := newCLI(t)
	c.file("selected.txt", "original\n")
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			if r.Header.Get("Authorization") != "Bearer "+planAccess {
				t.Error("wrong catalog account")
			}
			fmt.Fprint(w, `{"models":[{"slug":"chosen-plan-model","visibility":"list"}]}`)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/v1/responses" || !strings.Contains(string(body), `"model":"chosen-plan-model"`) || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Errorf("incorrect explicit route: %s %s", r.URL.Path, body)
		}
		if requests.Add(1) == 1 {
			complete(w, []obj{planTool(editCall("call_provider_edit", "selected.txt", "must need approval\n"))}, nil)
			return
		}
		if toolResults(t, string(body))["call_provider_edit"].(obj)["error"] != "action denied" {
			t.Error("new session inherited auto-write")
		}
		answer(w, "denied on selected route", nil)
	})
	loginPlan(t, c, server.URL)
	account := activeProviderAccount(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--model", "original-model", "--workflow", "direct", "--auto-write"))
	original := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(original)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	p.see("> chosen-plan-model")
	p.keys("\r")
	p.see("Open new session")
	p.keys(openProviderKey)
	screen := p.see("New session: ")
	selected := regexp.MustCompile(`New session: ([a-f0-9]{32})`).FindStringSubmatch(screen)[1]
	if selected == original {
		t.Fatal("provider selection rewrote existing session")
	}
	p.see("per-edit approval")
	if requests.Load() != 0 {
		t.Fatal("route selection started inference")
	}
	// The current invocation still owns its new session, but releases the old one.
	assertResumeRefused(t, c.chatGPT(server.URL, "", "", "resume", selected), "lock session log")
	if _, after := c.session(original); after != before {
		t.Fatal("route selection changed original evidence")
	}
	p.keys("edit selected file\r")
	p.see("Review pending")
	c.content("selected.txt", "original\n")
	p.keys("\x12")
	p.see("selected.txt")
	p.keys("n")
	p.see("denied on selected route")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	events, raw := c.session(selected)
	header := events[0]["data"].(obj)
	for key, want := range map[string]string{"provider": "chatgpt", "endpoint": "https://api.openai.com/v1", "account": account, "model": "chosen-plan-model"} {
		if header[key] != want {
			t.Errorf("saved %s = %v, want %s", key, header[key], want)
		}
	}
	if strings.Contains(raw, "edit.authorized") || requests.Load() != 2 {
		t.Fatal("unexpected work or inherited auto-write")
	}
	c.content("selected.txt", "original\n")
	resumed := startTUI(t, c, server.URL, providerTUIArgs("tui", "--resume", selected, "--workflow", "direct"))
	resumed.seeFlow("Route: chatgpt · https://api.openai.com/v1 · " + account + " · chosen-plan-model")
	resumed.keys("/provider\r")
	resumed.see("chosen-plan-model")
	resumed.seeFlow("Pinned session account: " + account)
	resumed.keys("\x04")
	resumed.restored(0)
}

func TestTUIProviderInvalidChoiceAndEscapeKeepCurrentInvocation(t *testing.T) {
	c := newCLI(t)
	c.file("selected.txt", "original\n")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		if requests.Add(1) == 1 {
			complete(w, []obj{editCall("call_original_edit", "selected.txt", "original grant remains\n")}, nil)
			return
		}
		answer(w, "original route remains", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("invalid-route\r")
	p.see("Invalid route")
	p.keys("\x1b")
	p.see("Session: " + id)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("endpoint:not-configured\r")
	p.see("Model ID")
	p.keys("explicit-model\r")
	p.see("Provider selection refused")
	p.keys("\x1b")
	p.see("session auto-write")
	if _, after := c.session(id); after != before || requests.Load() != 0 {
		t.Fatal("invalid choice or Escape changed session or inferred")
	}
	assertResumeRefused(t, c.cmd("", "resume", id), "lock session log")
	p.keys("perform original edit\r")
	p.see("original route remains")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("selected.txt", "original grant remains\n")
	if requests.Load() != 2 {
		t.Fatal("invalid route silently fell back")
	}
}

func TestTUIProviderIsIdleOnly(t *testing.T) {
	c := newCLI(t)
	ready, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		close(ready)
		select {
		case <-release:
			answer(w, "same route", nil)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	defer close(release)
	p := startTUI(t, c, server.URL)
	p.keys("wait\r")
	<-ready
	p.keys("/provider\r")
	p.see("/provider is available only while idle")
	p.keys("\x13")
	p.see("task.finished: stopped")
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("\x04")
	p.restored(0)
}

func TestTUIProviderSaveRefusesAccountRotationAfterReview(t *testing.T) {
	c := newCLI(t)
	var operations atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		operations.Add(1)
		if r.URL.Path != "/v1/models" {
			t.Error("route choice must not infer")
			return
		}
		fmt.Fprint(w, `{"models":[{"slug":"new-model","visibility":"list"}]}`)
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "chatgpt", "--model", "original-model", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	reviewProvider(p, "chatgpt", "new-model")
	other := planServer(t, "different-subject", func(w http.ResponseWriter, r *http.Request) {
		operations.Add(1)
		t.Error("route choice silently rotated accounts")
		planReply(w)
	})
	out := expectExit(t, c.chatGPT(other.URL, "", "", "accounts", "login", "openai", "--new"), 0)
	var second string
	for _, field := range strings.Fields(string(out)) {
		if len(field) == 64 {
			second = field
			break
		}
	}
	expectExit(t, c.chatGPT(other.URL, "", "", "accounts", "use", "openai", "--account", second), 0)
	p.keys(saveProviderKey)
	p.seeFlow("ChatGPT connection changed")
	assertProviderSessionCount(t, c, 1)
	if _, err := os.Stat(filepath.Join(c.home, ".config", "thras", "config.yaml")); !os.IsNotExist(err) {
		t.Fatal("stale ChatGPT review created a config", err)
	}
	assertResumeRefused(t, c.chatGPT(server.URL, "", "", "resume", id), "lock session log")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); after != before || operations.Load() != 1 {
		t.Fatal("refusal altered original evidence or performed remote operation")
	}
}
