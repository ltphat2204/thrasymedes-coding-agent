//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTUISessionSwitchDropsFreshInvocationAutoWriteGrant(t *testing.T) {
	c := newCLI(t)
	c.file("selected.txt", "original\n")
	targetID := idleSession(t, "jsonl", expectExit(t, c.cmd("", "chat", "--output", "jsonl"), 0))
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		round := rounds.Add(1)
		if round%2 == 1 {
			complete(w, []obj{editCall(fmt.Sprintf("call_switch_edit_%d", round), "selected.txt", "must need approval\n")}, nil)
			return
		}
		if toolResults(t, body)[fmt.Sprintf("call_switch_edit_%d", round-1)].(obj)["error"] != "action denied" {
			t.Error("edit inherited invocation authority after switching/resume")
		}
		answer(w, "denied after switch", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
	p.see("auto-write")
	originalID := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.keys("\x1b[B")
	p.see("Selected: " + targetID)
	p.keys("\r")
	p.see("Session: " + targetID)
	denyEdit := func(p *terminal) {
		t.Helper()
		p.await("per-edit status without stale grant", func(screen, _ string) bool {
			return strings.Contains(screen, "per-edit approval") && !strings.Contains(screen, "auto-write")
		})
		p.keys("edit selected file\r")
		p.see("Review pending")
		c.content("selected.txt", "original\n")
		p.keys("\x12")
		p.see("selected.txt")
		p.keys("n")
		p.see("denied after switch")
		p.see("task.finished: completed")
		p.see("per-edit approval")
	}
	denyEdit(p)
	// Returning to the original opted-in session is a resume too, not a way
	// to recover the grant from its original invocation.
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.see("Selected: " + originalID)
	p.keys("\r")
	p.see("Session: " + originalID)
	denyEdit(p)
	p.keys("\x04")
	p.restored(0)
	// Closing and reopening the selected controller must not resurrect it either.
	resumed := startTUI(t, c, server.URL, resumeTUIArgs(originalID))
	denyEdit(resumed)
	resumed.keys("\x04")
	resumed.restored(0)
	c.content("selected.txt", "original\n")
	if rounds.Load() != 6 {
		t.Fatalf("switch/reopen dispatched unexpected work: %d requests", rounds.Load())
	}
	for id, wantDenials := range map[string]int{targetID: 1, originalID: 2} {
		history, raw := c.session(id)
		var denials int
		for _, event := range history {
			switch event["type"] {
			case "edit.authorized", "tool.started":
				t.Fatalf("grant survived switch/resume: %s", raw)
			case "approval.decided":
				if event["data"].(obj)["decision"] == "denied" {
					denials++
				}
			}
		}
		if denials != wantDenials {
			t.Fatalf("missing durable denials: %s", raw)
		}
		if checkpoints := checkpointList(t, c, id); len(checkpoints) != 0 {
			t.Fatalf("denied edits produced checkpoints: %v", checkpoints)
		}
	}
}
