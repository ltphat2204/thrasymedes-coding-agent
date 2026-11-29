//go:build darwin || linux

package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestTUIWorkflowExactReviewDenialUsesHeldSession(t *testing.T) {
	c := newCommitFixture(t, true)
	source, review := c.review()
	gate, _ := c.propose(3, source, review)
	head := c.git("rev-parse", "HEAD")
	indexPath := filepath.Join(c.workspace, ".git", "index")
	index := worktreeContents(t, indexPath)
	_, before := c.session(source)
	server, calls := workflowOfflineServer(t)
	p := startTUI(t, c.cliFixture, server.URL, resumeTUIArgs(source))
	p.keys("/workflow\r")
	p.see("Workflow · r review exact pending commit")
	p.keys("r")
	p.see("Read full review")
	p.keys("\x1b[F")
	p.see("REVIEW commit")
	p.seeFlow("No check ran against the exact candidate tree")
	p.keys("n")
	p.see("Commit gate resolved")
	p.see(string(session.GateRejected))
	// Still holding the same controller; no close/reopen workaround.
	assertResumeRefused(t, c.cmd("", "resume", source), "lock session log")
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 || c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("denial changed Git or dispatched inference")
	}
	_, after := c.session(source)
	if after == before {
		t.Fatal("denial has no durable receipt")
	}
	shown, _ := c.runGate(0, "status", source)
	if shown.ID != gate.ID || shown.Status != session.GateRejected {
		t.Fatalf("wrong denial: %+v", shown)
	}
}
