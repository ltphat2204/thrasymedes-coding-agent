//go:build darwin || linux

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"

	"strings"
	"sync/atomic"
	"testing"
	"thrasymedes/internal/domain/session"
)

func TestTUILocalCommandsNeverReachModelAndEscapeReturnsToComposer(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body := readRequest(t, r)
		if strings.Contains(string(body), "/help") || strings.Contains(string(body), "/not-a-command") {
			t.Error("local command leaked into model input")
		}
		answer(w, "ordinary prompt reached model", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("/help\r")
	p.see("Local commands")
	p.see("/help")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	p.keys("/not-a-command\r")
	p.see("Unknown local command")
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.keys("\x1b")
	p.see("Unknown local command")
	p.keys("ordinary prompt\r")
	p.see("ordinary prompt reached model")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	if requests.Load() != 1 {
		t.Fatalf("commands submitted model turns: %d requests", requests.Load())
	}
}

func TestTUISessionsSelectsNonlatestPinnedWorkspaceWithoutAdvancingGate(t *testing.T) {
	c := newCLI(t)
	target := c
	target.workspace = t.TempDir()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		t.Error("local session selection dispatched inference")
		answer(w, "must not run", nil)
	}))
	t.Cleanup(server.Close)
	out := expectExit(t, target.cmd(server.URL, "run", "--model", "older-pinned-model", "--output", "json", "--non-interactive", "Clarify parser ownership"), 3)
	var gate session.Gate
	if err := json.Unmarshal(out, &gate); err != nil || gate.Status != session.GatePending {
		t.Fatalf("pending gate: %s %v", out, err)
	}
	targetID, _, _ := strings.Cut(gate.ID, ":")
	_, targetBefore := target.session(targetID)
	// A newer saved session makes choosing the old gate distinct from "latest".
	newer := idleSession(t, "jsonl", expectExit(t, c.cmd("", "chat", "--model", "newer-model", "--output", "jsonl"), 0))
	p := startTUI(t, c, server.URL)
	screen := p.see("Session: ")
	current := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(screen)[1]
	p.keys("/help\r")
	p.see("/sessions")
	p.keys("\x1b")
	p.see("Ctrl-D exit")
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.see(current)
	p.see(newer)
	p.keys("\x1b[B\x1b[B")
	p.see("older-pinned-model")
	p.keys("\r")
	p.see("Session: " + targetID)
	p.see("older-pinned-model")
	p.seeFlow(target.workspace)
	p.seeFlow("waiting for a fresh instruction")
	// New ownership is exclusive, and old ownership was released while UI lives.
	assertResumeRefused(t, target.cmd("", "resume", targetID), "lock session log")
	if got := idleSession(t, "jsonl", expectExit(t, c.cmd("", "resume", "--output", "jsonl", current), 0)); got != current {
		t.Fatal("old controller was not released")
	}
	p.keys("\x04")
	p.restored(0)
	if _, after := target.session(targetID); after != targetBefore || requests.Load() != 0 {
		t.Fatal("selection submitted a turn or changed gate history")
	}
	var shown session.Gate
	out = expectExit(t, target.cmd("", "gate", "show", gate.ID), 0)
	if err := json.Unmarshal(out, &shown); err != nil || shown.Status != session.GatePending || shown.Fingerprint != gate.Fingerprint {
		t.Fatalf("selection altered pending gate: %s (%v)", out, err)
	}
	// Reopen again through the TUI: lease release must not rely on CLI gate routing.
	p2 := startTUI(t, target, "", resumeTUIArgs(targetID))
	p2.see("Session: " + targetID)
	p2.keys("\x04")
	p2.restored(0)
}

func TestTUISessionsBusySelectionKeepsOriginalController(t *testing.T) {
	c := newCLI(t)
	targetID := completedRun(t, c)
	_, before := c.session(targetID)
	owner := c.cmd("", "resume", targetID)
	input, err := owner.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := owner.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Process.Kill(); _ = owner.Wait() })
	if line, err := bufio.NewReader(stderr).ReadString('\n'); err != nil || !strings.Contains(line, targetID) {
		t.Fatalf("owner not ready: %q %v", line, err)
	}
	p := startTUI(t, c, "")
	current := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.keys("\x1b[B")
	p.see("Selected: " + targetID)
	p.keys("\r")
	p.see("Session switch refused")
	p.seeFlow("another invocation may be using it")
	p.see("Session: " + current)
	assertResumeRefused(t, c.cmd("", "resume", current), "lock session log")
	if _, after := c.session(targetID); after != before {
		t.Fatal("busy target was changed")
	}
	p.keys("\x04")
	p.restored(0)
	_ = input.Close()
	if err := owner.Wait(); err != nil {
		t.Fatalf("busy refusal disturbed owning process: %v", err)
	}
}

func TestTUISessionsCannotSwitchDuringActiveTurn(t *testing.T) {
	c := newCLI(t)
	ready, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		close(ready)
		select {
		case <-release:
			answer(w, "still original session", nil)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	defer close(release)
	p := startTUI(t, c, server.URL)
	p.keys("wait for response\r")
	<-ready
	p.keys("/sessions\r")
	p.see("/sessions is available only while idle")
	p.keys("\x13")
	p.see("task.finished: stopped")
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.keys("\x1b")
	p.see("task.finished: stopped")
	p.keys("\x04")
	p.restored(0)
}
