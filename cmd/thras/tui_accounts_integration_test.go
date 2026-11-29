//go:build darwin || linux

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"thrasymedes/internal/infrastructure/session"
)

// Exercise the combined production command dispatch against actual saved routes,
// controller leases and an exact pending Git proposal. Cancellation is only a
// request: the account adapter's drain barrier, not Esc, ends the busy interval.
func TestTUIAccountPendingCannotSwitchRouteSessionOrResolveWorkflow(t *testing.T) {
	c := newCommitFixture(t, true)
	source, review := c.review()
	gate, _ := c.propose(3, source, review)
	target := idleSession(t, "jsonl", expectExit(t, c.cmd("", "chat", "--model", "other-saved-route", "--output", "jsonl"), 0))
	_, before := c.session(source)
	_, targetBefore := c.session(target)
	head := c.git("rev-parse", "HEAD")
	indexPath := filepath.Join(c.workspace, ".git", "index")
	index := worktreeContents(t, indexPath)
	journals := func() []string {
		t.Helper()
		paths, err := filepath.Glob(filepath.Join(c.home, "state", "thras", "sessions", "*", "session.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		return paths
	}
	journalCount := len(journals())
	draining, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	releaseDrain := func() { once.Do(func() { close(release) }) }
	var browser, registrations, unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/browser":
			browser.Add(1)
			<-r.Context().Done()
		case "/registrations":
			registrations.Add(1)
			accountJSON(w, accountReply{})
		case "/drain":
			close(draining)
			select {
			case <-release:
				accountJSON(w, accountReply{})
			case <-r.Context().Done():
			}
		default:
			unexpected.Add(1)
			accountJSON(w, accountReply{})
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(releaseDrain)
	p := startTUI(t, c.cliFixture, server.URL, resumeTUIArgs(source), accountProcess(server.URL), func(cmd *exec.Cmd) {
		cmd.Env = append(cmd.Env, "THRAS_TEST_ACCOUNT_DRAIN=yes")
	})
	p.keys("/login\r")
	p.see("Waiting for ChatGPT browser sign-in")
	// While the browser owns the secondary screen, route/session/workflow input
	// is not dispatched and Enter/y cannot become commit or route consent.
	p.keys("/provider\r/sessions\r/workflow " + source + "\rry\r")
	p.resize(81, 24)
	p.see("Waiting for ChatGPT browser sign-in")
	p.keys("\x1b")
	select {
	case <-draining:
	case <-time.After(5 * time.Second):
		t.Fatal("account adapter did not enter drain")
	}
	p.see("account cancellation pending")
	p.keys("/provider\r")
	p.see("/provider is available only while idle")
	p.keys("/sessions\r")
	p.see("/sessions is available only while idle")
	p.keys("/workflow\r")
	p.see("/workflow is available only while idle")
	p.keys("/workflow " + source + "\r")
	p.see("/workflow is available only while idle")
	p.keys("/workflow-unknown " + source + "\r")
	p.see("Unknown local command (not sent to model)")
	p.keys("ry\r")
	p.see("Account operation still active; draft was not submitted")
	p.keys("/login\r")
	p.see("/login is available only while idle")
	p.keys("/logout\r")
	p.see("/logout is available only while idle")
	assertResumeRefused(t, c.cmd("", "resume", source), "lock session log")
	assertAccountJournalUnchanged(t, c.cliFixture, source, before)
	assertAccountJournalUnchanged(t, c.cliFixture, target, targetBefore)
	if c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) || len(journals()) != journalCount || registrations.Load() != 0 {
		t.Fatal("pending account work changed Git, queried an account or created a route session")
	}
	c.content("work.txt", "new\n")
	// Core completion, not a second cancellation or a timer, permits navigation.
	releaseDrain()
	p.see("ChatGPT sign-in cancelled")
	p.keys("\x1b")
	p.see("Session: " + source)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("\x1b")
	p.see("Session: " + source)
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.see(target)
	p.keys("\x1b")
	p.see("Session: " + source)
	p.keys("/workflow " + source + "\r")
	p.see("Workflow · r review exact pending commit")
	p.keys("\x1b[6~")
	p.seeFlow(gate.Fingerprint)
	p.see(string(session.GatePending))
	p.keys("r")
	p.see("Read full review")
	p.keys("\x1b[F")
	p.see("REVIEW commit")
	p.seeFlow("Only the reviewed unit")
	p.keys("\x04")
	p.restored(0)
	assertAccountJournalUnchanged(t, c.cliFixture, source, before)
	assertAccountJournalUnchanged(t, c.cliFixture, target, targetBefore)
	shown, _ := c.runGate(3, "status", source)
	if shown.ID != gate.ID || shown.Fingerprint != gate.Fingerprint || shown.Status != session.GatePending || c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) || len(journals()) != journalCount {
		t.Fatal("account overlap advanced a workflow gate or changed Git/routes")
	}
	if browser.Load() != 1 || registrations.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("browser=%d registrations=%d unexpected account/provider/inference calls=%d", browser.Load(), registrations.Load(), unexpected.Load())
	}
	assertNoAccountSecrets(t, p)
}
