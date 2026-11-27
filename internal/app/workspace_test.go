package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

func TestWorkspaceLSPRequiresExplicitOptIn(t *testing.T) {
	_, err := app.QueryWorkspaceLSP(t.Context(), app.WorkspaceRequest{Workspace: t.TempDir()}, app.LSPRequest{}, false, func() {
		t.Fatal("about to enable the language server without consent")
	}, sessionruntime.LSPDependencies())
	if err == nil || !strings.Contains(err.Error(), "LSP is disabled") {
		t.Fatalf("query without consent: %v", err)
	}
}

func TestWorkspaceAPIInspectsAndRestoresExistingCheckpoint(t *testing.T) {
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	identity := session.IdentifyFile(info)
	// An older journal can omit workspace_mode. Leave it open exclusively while
	// checking the read APIs, which must not need the write lock.
	log, err := session.Create(session.Header{Workspace: workspace, Device: identity.Device, Inode: identity.Inode, Provider: "fixture", Model: "fixture"}, info)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	deps := sessionruntime.WorkspaceDependencies()
	req := app.WorkspaceRequest{Workspace: workspace, SessionID: log.ID}
	if checkpoints, err := app.ListWorkspaceCheckpoints(req, deps); err != nil || checkpoints == nil || len(checkpoints) != 0 {
		t.Fatalf("empty checkpoint list = %#v, %v", checkpoints, err)
	}

	path := filepath.Join(workspace, "file.txt")
	write := func(text string) session.FileState {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return session.Snapshot(text, info.Mode().Perm(), info)
	}
	before := write("user baseline\nold\n")
	taskID := log.NextTaskID()
	start, err := log.Record(taskID, "tool.started", "", agent.Call{Name: "edit_file", Arguments: `{"path":"file.txt"}`})
	if err != nil {
		t.Fatal(err)
	}
	const updated = "user baseline\nnew\n"
	staged := filepath.Join(workspace, "staged")
	if err := os.WriteFile(staged, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	stagedInfo, err := os.Stat(staged)
	if err != nil {
		t.Fatal(err)
	}
	after := session.Snapshot(updated, stagedInfo.Mode().Perm(), stagedInfo)
	checkpoint := log.NextTaskID()
	if err := log.RecordEdit(start.ID, session.Transition{Path: "file.txt", Before: before, After: after, Parent: identity}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, path); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Record(taskID, "tool.completed", start.ID, agent.Message{Result: &agent.ToolResult{}}); err != nil {
		t.Fatal(err)
	}
	checkpoints, err := app.ListWorkspaceCheckpoints(req, deps)
	want := app.WorkspaceCheckpoint{ID: checkpoint, Path: "file.txt", Status: "completed"}
	if err != nil || len(checkpoints) != 1 || checkpoints[0] != want {
		t.Fatalf("checkpoint list = %#v, %v; want %#v", checkpoints, err, want)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	write("later user edit\nnew\n")
	var diff bytes.Buffer
	if err := app.WriteWorkspaceDiff(ctx, req, &diff, deps); err != nil {
		t.Fatal(err)
	}
	if patch := diff.String(); !strings.Contains(patch, "-old\n+new\n") || strings.Contains(patch, "user") {
		t.Fatalf("diff included non-agent changes: %q", patch)
	}
	undo := app.UndoWorkspaceRequest{Workspace: workspace, CheckpointID: checkpoint}
	if err := app.UndoWorkspaceCheckpoint(ctx, undo, deps); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("undo of a stale checkpoint: %v", err)
	}
	write(after.Bytes)
	if err := app.UndoWorkspaceCheckpoint(ctx, undo, deps); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != before.Bytes {
		t.Fatalf("restored file = %q, %v; want %q", got, err, before.Bytes)
	}
	diff.Reset()
	if err := app.WriteWorkspaceDiff(ctx, req, &diff, deps); err != nil || diff.Len() != 0 {
		t.Fatalf("diff after undo = %q, %v", diff.String(), err)
	}
}
