//go:build darwin || linux

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func workflowOfflineServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		t.Error("workflow view or decision dispatched inference")
		answer(w, "must not run", nil)
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

func TestTUIWorkflowInspectionDoesNotAdvanceCommitGate(t *testing.T) {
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
	p.see("Workflow")
	p.seeFlow("Profile")
	p.seeFlow("Tickets")
	p.keys("\x1b[6~") // PgDn: pending gate appears after the workflow explanation.
	p.seeFlow(gate.Fingerprint)
	p.see(string(session.GatePending))
	p.keys("y\r") // Status is not a review, and Enter is not consent.
	p.keys("\x04")
	p.restored(0)
	if calls.Load() != 0 || c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
		t.Fatal("inspection granted authority or changed Git")
	}
	if _, after := c.session(source); after != before {
		t.Fatal("inspection appended journal history")
	}
	shown, _ := c.runGate(3, "status", source)
	if shown.ID != gate.ID || shown.Status != session.GatePending || shown.Fingerprint != gate.Fingerprint {
		t.Fatalf("inspection advanced gate: %+v", shown)
	}
	if !strings.Contains(string(shown.Action), "Only the reviewed unit") {
		t.Fatal("fixture lost exact proposal")
	}
}
