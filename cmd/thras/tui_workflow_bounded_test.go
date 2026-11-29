//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestTUIWorkflowUsesHeldSnapshotAndRefusesOversizedNamedJournal(t *testing.T) {
	c := newCLI(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(c.home, "state"))
	server, calls := workflowOfflineServer(t)
	first := startTUI(t, c, server.URL)
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(first.see("Session: "))[1]
	first.keys("\x04")
	first.restored(0)
	info, err := os.Stat(c.workspace)
	if err != nil {
		t.Fatal(err)
	}
	log, err := session.Open(id, info)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := log.Record("", "fixture.retained", "", strings.Repeat("x", 900<<10)); err != nil {
			log.Close()
			t.Fatal(err)
		}
	}
	log.Close()
	namedPath := filepath.Join(c.home, "state", "thras", "sessions", id, "session.jsonl")
	namedBefore := worktreeContents(t, namedPath)
	p := startTUI(t, c, server.URL)
	held := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	heldPath := filepath.Join(c.home, "state", "thras", "sessions", held, "session.jsonl")
	file, err := os.OpenFile(heldPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(strings.Repeat(" ", 5<<20) + "\n")
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	heldBefore := worktreeContents(t, heldPath)
	p.keys("/workflow\r")
	p.see("No recorded workflow/profile decision.")
	p.keys("\x1b")
	p.see("per-edit approval")
	p.keys("/workflow " + id + "\r")
	p.see("Workflow inspection failed")
	p.seeFlow("workflow inspection unavailable")
	p.seeFlow("inspection load limit exceeded")
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 || !bytes.Equal(namedBefore, worktreeContents(t, namedPath)) || !bytes.Equal(heldBefore, worktreeContents(t, heldPath)) {
		t.Fatal("local workflow views invoked inference or changed journal evidence")
	}
}
