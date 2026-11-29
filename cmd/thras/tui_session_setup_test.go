//go:build darwin || linux

package main

import (
	"regexp"
	"testing"
)

func TestTUISessionSetupKeepsManagedNoticesAcrossEntryAndSwitch(t *testing.T) {
	c, source := worktreeFixture(t)
	c.file("tracked.txt", "baseline\n")
	worktreeGit(t, source, "add", ".")
	worktreeGit(t, source, "commit", "-qm", "base")
	head := worktreeGit(t, source, "rev-parse", "HEAD")
	server, calls := workflowOfflineServer(t)
	first := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--workflow", "direct", "--workspace", "worktree", "--auto-write"))
	first.see("session auto-write")
	first.see("Managed worktree:")
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(first.see("Session: "))[1]
	first.keys("\x04")
	first.restored(0)
	events, before := c.session(id)
	workspace := events[0]["data"].(obj)["workspace"].(string)

	p := startTUI(t, c, server.URL)
	direct := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	p.resize(160, 36)
	p.keys("/sessions\r")
	p.see("Saved sessions")
	p.keys("\x1b[B") // The fresh controller is latest; the managed session is next.
	p.see("Selected: " + id)
	p.keys("\r")
	p.see("Resumed locally")
	p.seeFlow("Managed worktree: " + workspace)
	p.see("Git boundary:")
	p.see("per-edit approval")
	// Keep existing workspace validation: a managed linked checkout is not a
	// fresh direct-session workspace. Return to the original direct checkout.
	p.keys("/sessions\r")
	p.see("Selected: " + direct)
	p.keys("\r")
	p.seeFlow("Session: " + direct)
	p.see("Resumed locally")
	// A route selection remains a NEW invocation with per-edit approval. The
	// shared presentation setup must also retain its Git-boundary warning.
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("openai\r")
	p.see("Model ID")
	p.keys("selected-offline-model\r")
	p.see("Open new session")
	p.keys(openProviderKey)
	p.see("New session:")
	p.see("selected-offline-model")
	p.see("Git boundary:")
	p.see("per-edit approval")
	p.seeFlow("Selected route pinned to this NEW session; waiting for a fresh instruction.")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); after != before || calls.Load() != 0 || worktreeGit(t, source, "rev-parse", "HEAD") != head || worktreeGit(t, source, "status", "--porcelain") != "" {
		t.Fatal("presentation handoffs changed the saved session/workspace or dispatched inference")
	}
}
