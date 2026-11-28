package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"path/filepath"
	"testing"
	values "thrasymedes/internal/domain/session"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func TestSavedSessionQueryIsBoundedReadOnlyAndIncludesPinnedSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	deps := sessionDependencies()
	var ids []string
	var workspaces []string
	var held *app.Session
	for _, model := range []string{"older-model", "middle-model", "newest-model"} {
		workspace := t.TempDir()
		s, err := app.Open(t.Context(), app.Config{Dependencies: deps, Workspace: workspace, Provider: "openai", Model: model, OpenAIKey: "offline-query-key", WorkflowMode: "direct"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID())
		workspaces = append(workspaces, s.WorkspacePath())
		if held != nil {
			held.Close()
		}
		held = s
	}
	defer held.Close()
	path := filepath.Join(home, "state", "thras", "sessions", held.ID(), "session.jsonl")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page, err := core.ListSavedSessions(t.Context(), deps, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 2 || !page.Truncated {
		t.Fatalf("unbounded query: %+v", page)
	}
	if got := page.Sessions[0]; got.ID != ids[2] || got.Workspace != workspaces[2] || got.Provider != "openai" || got.Model != "newest-model" {
		t.Fatalf("pinned summary: %+v", got)
	}
	if page.Sessions[1].ID != ids[1] {
		t.Fatalf("nonlatest omitted: %+v", page)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("read query changed held session: %v", err)
	}
	if _, err := core.ListSavedSessions(t.Context(), deps, 51); err == nil {
		t.Fatal("unbounded limit accepted")
	}
}

func TestSavedSessionQueryOmitsUnsafeUnsupportedAndOversizedHeaders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	deps := sessionDependencies()
	workspace := t.TempDir()
	identity, err := deps.InspectWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	base := values.Header{Workspace: workspace, Device: identity.Device, Inode: identity.Inode, Provider: "openai", Model: "saved-model", CredentialFingerprint: "private-fingerprint-not-for-presentation"}
	create := func(header values.Header) (string, string) {
		t.Helper()
		journal, err := deps.CreateJournal(header, identity)
		if err != nil {
			t.Fatal(err)
		}
		id := journal.SessionID()
		if err := journal.Close(); err != nil {
			t.Fatal(err)
		}
		return id, filepath.Join(home, "state", "thras", "sessions", id, "session.jsonl")
	}
	validID, validPath := create(base)
	_, badMode := create(base)
	if err := os.Chmod(badMode, 0644); err != nil {
		t.Fatal(err)
	}
	_, symlink := create(base)
	if err := os.Remove(symlink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(validPath, symlink); err != nil {
		t.Fatal(err)
	}
	_, alias := create(base)
	if err := os.Link(alias, filepath.Join(home, "alias")); err != nil {
		t.Fatal(err)
	}
	_, badEnvelope := create(base)
	if err := os.WriteFile(badEnvelope, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	oversized := base
	oversized.NPMChecks = []values.NPMCheck{{Definition: string(make([]byte, 70000))}}
	create(oversized)
	for _, header := range []values.Header{
		{Delegated: &values.DelegationScope{Parent: validID}},
		{PinnedReview: true},
		{TicketWorkflowOwner: validID},
		{TicketWorkflow: true},
	} {
		header.Workspace, header.Device, header.Inode = base.Workspace, base.Device, base.Inode
		header.Provider, header.Model = base.Provider, base.Model
		create(header)
	}
	page, err := core.ListSavedSessions(t.Context(), deps, 50)
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].ID != validID {
		t.Fatalf("unsafe or unsupported summaries: %+v (%v)", page, err)
	}
	data, _ := json.Marshal(page)
	if strings.Contains(string(data), "private-fingerprint-not-for-presentation") {
		t.Fatal("query exposed credential fingerprint")
	}
}

func TestSavedSessionQueryCapsDirectoryScanAndHonorsCancellation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	state := filepath.Join(home, "state")
	t.Setenv("XDG_STATE_HOME", state)
	deps := sessionDependencies()
	s, err := app.Open(t.Context(), app.Config{Dependencies: deps, Workspace: t.TempDir(), Provider: "openai", Model: "saved-model", OpenAIKey: "offline-query-key"})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	dir := filepath.Join(state, "thras", "sessions")
	// Invalid entries still consume the fixed I/O scan budget. A large archive
	// must not turn opening the view into an unbounded header/history walk.
	for i := 0; i < 257; i++ {
		if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("entry-%03d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	page, err := core.ListSavedSessions(t.Context(), deps, 50)
	if err != nil || !page.Truncated || len(page.Sessions) > 1 {
		t.Fatalf("scan budget not reported: %+v %v", page, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := core.ListSavedSessions(ctx, deps, 20); err != context.Canceled {
		t.Fatalf("cancelled query: %v", err)
	}
}
