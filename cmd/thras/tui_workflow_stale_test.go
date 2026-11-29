//go:build darwin || linux

package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestTUIWorkflowStaleReviewedApprovalNeverChangesHeadIndexOrGate(t *testing.T) {
	for _, tc := range []struct {
		name, diagnostic string
		change           func(commitFixture)
	}{
		{"index", "index changed", func(c commitFixture) { c.file("draft.txt", "external staged\n"); c.git("add", "draft.txt") }},
		{"base", "base", func(c commitFixture) { c.git("commit", "--allow-empty", "-qm", "external commit") }},
		{"reviewed file", "drifted", func(c commitFixture) { c.file("work.txt", "external replacement\n") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCommitFixture(t, true)
			source, review := c.review()
			gate, _ := c.propose(3, source, review)
			server, calls := workflowOfflineServer(t)
			p := startTUI(t, c.cliFixture, server.URL, resumeTUIArgs(source))
			p.keys("/workflow\r")
			p.see("Workflow · r review exact pending commit")
			p.keys("r")
			p.see("Read full review")
			p.keys("\x1b[F")
			p.see("REVIEW commit")
			tc.change(c)
			head := c.git("rev-parse", "HEAD")
			indexPath := filepath.Join(c.workspace, ".git", "index")
			index := worktreeContents(t, indexPath)
			_, before := c.session(source)
			p.keys("y")
			p.see("Commit gate refused or failed")
			p.seeFlow(tc.diagnostic)
			p.keys("\x04")
			p.restored(0)
			if calls.Load() != 0 || c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
				t.Fatal("stale approval changed HEAD/index")
			}
			if _, after := c.session(source); after != before {
				t.Fatal("stale approval recorded consent/start or advanced workflow")
			}
			shown, _ := c.runGate(3, "status", source)
			if shown.ID != gate.ID || shown.Status != session.GatePending {
				t.Fatal("stale review advanced gate")
			}
		})
	}
}

func TestTUIWorkflowEditConsentAndPushInputCannotAuthorizeCommit(t *testing.T) {
	c := newCommitFixture(t, true)
	source, _ := c.review() // An approved edit, but deliberately no commit proposal.
	head := c.git("rev-parse", "HEAD")
	indexPath := filepath.Join(c.workspace, ".git", "index")
	index := worktreeContents(t, indexPath)
	_, before := c.session(source)
	server, calls := workflowOfflineServer(t)
	p := startTUI(t, c.cliFixture, server.URL, resumeTUIArgs(source))
	p.keys("/workflow\r")
	p.see("Workflow · r review exact pending commit")
	p.keys("\x1b[6~")
	p.see("No commit proposal")
	p.keys("ry\r")
	p.keys("\x1b")
	p.see("waiting for a fresh instruction")
	p.keys("/workflow push\r")
	p.see("Workflow inspection failed")
	p.keys("/push\r")
	p.see("Unknown local command")
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 || c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("edit approval or push input changed Git")
	}
	if _, after := c.session(source); after != before {
		t.Fatal("edit consent or push input advanced journal")
	}
}
