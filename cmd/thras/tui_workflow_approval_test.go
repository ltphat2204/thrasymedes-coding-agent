//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestTUIWorkflowExactApprovalCommitsOnlyReviewedWork(t *testing.T) {
	c := newCommitFixture(t, true)
	c.file("staged.txt", "user staged\n")
	c.git("add", "staged.txt")
	c.file("staged.txt", "user unstaged atop staged\n")
	c.file("unstaged.txt", "user unstaged\n")
	c.file("draft.txt", "user untracked\n")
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
	p.keys("y\r") // Prior edit approval and status-screen input are not consent.
	p.keys("r")
	p.see("Read full review")
	p.seeFlow("Exact commit proposal")
	p.seeFlow(gate.Fingerprint)
	p.keys("y") // Long review has not been inspected to the end.
	// A round-trip resize waits for input handling; approval is still unavailable.
	p.resize(81, 24)
	p.see("Read full review")
	if c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("uninspected review authorized commit")
	}
	if _, after := c.session(source); after != before {
		t.Fatal("opening review wrote consent")
	}
	p.keys("\x1b[F")
	p.see("REVIEW commit")
	p.seeFlow("Only the reviewed unit")
	p.seeFlow("No check ran against the exact candidate tree")
	p.keys("\tyn\r") // Optional reason is text, not a decision.
	p.see("optional reason (local only): yn")
	if c.git("rev-parse", "HEAD") != head {
		t.Fatal("reason text committed work")
	}
	p.keys("y")
	p.see("Commit gate resolved")
	p.see(string(session.GateFinished))
	p.see("Commit outcome")
	assertResumeRefused(t, c.cmd("", "resume", source), "lock session log")
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 {
		t.Fatal("commit dispatched inference")
	}
	committed := c.git("rev-parse", "HEAD")
	if committed == head || c.git("rev-parse", "HEAD^") != head || c.git("diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD") != "work.txt" || c.git("show", "HEAD:work.txt") != "new" || c.git("log", "-1", "--format=%s") != "Only the reviewed unit" {
		t.Fatal("wrong commit content or parent")
	}
	if c.git("show", ":staged.txt") != "user staged" || c.git("diff", "--cached", "--name-only") != "staged.txt" {
		t.Fatal("unrelated staged work changed")
	}
	c.content("staged.txt", "user unstaged atop staged\n")
	c.content("unstaged.txt", "user unstaged\n")
	c.content("draft.txt", "user untracked\n")
	shown, _ := c.runGate(0, "status", source)
	var outcome struct{ Commit string }
	if shown.ID != gate.ID || shown.Status != session.GateFinished || json.Unmarshal(shown.Outcome, &outcome) != nil || outcome.Commit != committed {
		t.Fatalf("wrong durable gate outcome: %+v", shown)
	}
	_, after := c.session(source)
	// Exactly the commit decision/start/finish, no workflow continuation/task.
	for _, kind := range []string{"gate.decided", "gate.started", "gate.finished"} {
		if strings.Count(after, `"type":"`+kind+`"`)-strings.Count(before, `"type":"`+kind+`"`) != 1 {
			t.Fatalf("wrong %s receipt delta", kind)
		}
	}
	if strings.Count(after, `"type":"task.started"`) != strings.Count(before, `"type":"task.started"`) {
		t.Fatal("commit approval dispatched the next workflow turn")
	}
	// Reopen and inspect a finished gate: there is no replay or implicit authority.
	p2 := startTUI(t, c.cliFixture, server.URL, resumeTUIArgs(source))
	p2.keys("/workflow\r")
	p2.see("Workflow")
	p2.keys("ry\r")
	p2.keys("\x04")
	p2.restored(0)
	if _, reopened := c.session(source); reopened != after || c.git("rev-parse", "HEAD") != committed {
		t.Fatal("reopen replayed gate")
	}
}
