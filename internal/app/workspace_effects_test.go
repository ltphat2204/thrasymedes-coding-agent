package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

// Exercise the same public session and workspace capabilities as the CLI, with
// deterministic model I/O but real journals, approval policy, leases and files.
func TestWorkspaceAPIApprovedEditsAndUndoUseSharedPolicy(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work", "denied"} {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("original\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(workspace, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	var requests int
	cfg := app.Config{Dependencies: sessionDependencies(), Workspace: workspace, Model: "gpt-4.1-mini", OpenAIKey: "sk-fixture", WorkflowMode: "direct", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		requests++
		if requests > 1 {
			return response(completed(`[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}]`)), nil
		}
		var calls []map[string]string
		for _, edit := range []struct{ id, path, text string }{{"first", "work", "first\n"}, {"second", "work", "second\n"}, {"denied", "denied", "forbidden\n"}} {
			args, _ := json.Marshal(map[string]string{"path": edit.path, "content": edit.text})
			calls = append(calls, map[string]string{"type": "function_call", "id": "fc_" + edit.id, "call_id": edit.id, "name": "edit_file", "arguments": string(args), "status": "completed"})
		}
		data, _ := json.Marshal(calls)
		return response(completed(string(data))), nil
	})}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var last app.TurnEvent
	var approvals, starts, completions int
	_, outcome, err := s.Turn(t.Context(), "Edit twice and deny the third", func(_ context.Context, title string) agent.Decision {
		approvals++
		if last.Approval == nil {
			t.Fatalf("request not announced before approval: %+v", last)
		}
		if strings.Contains(title, "denied") {
			check("denied", "original\n")
			return agent.Denied
		}
		want := "original\n"
		if approvals == 2 {
			want = "first\n"
		}
		check("work", want)
		return agent.Approved
	}, func(e app.TurnEvent) error {
		last = e
		if e.Type == "tool.started" {
			starts++
			want := "original\n"
			if starts == 2 {
				want = "first\n"
			}
			check("work", want)
		}
		if e.Type == "tool.completed" {
			completions++
			want := "first\n"
			if completions > 1 {
				want = "second\n"
			}
			check("work", want)
		}
		return nil
	})
	if err != nil || outcome.Status != "completed" || approvals != 3 || starts != 2 || completions != 3 {
		t.Fatalf("turn = %+v, %v; approvals=%d starts=%d completions=%d", outcome, err, approvals, starts, completions)
	}
	deps := sessionruntime.WorkspaceDependencies()
	req := app.WorkspaceRequest{Workspace: workspace, SessionID: s.ID()}
	checkpoints, err := app.ListWorkspaceCheckpoints(req, deps)
	if err != nil || len(checkpoints) != 2 || checkpoints[0].Status != "completed" || checkpoints[1].Status != "completed" {
		t.Fatalf("approved checkpoints = %+v, %v", checkpoints, err)
	}
	s.Close()
	undo := app.UndoWorkspaceRequest{Workspace: workspace, CheckpointID: checkpoints[0].ID}
	if err := app.UndoWorkspaceCheckpoint(t.Context(), undo, deps); err == nil || !strings.Contains(err.Error(), "newest unreverted") {
		t.Fatalf("older checkpoint accepted: %v", err)
	}
	check("work", "second\n")

	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	release, err := broker.LockWorkspaceMutation(t.Context(), workspace, info)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	undo.CheckpointID = checkpoints[1].ID
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	if err := app.UndoWorkspaceCheckpoint(ctx, undo, deps); err == nil {
		t.Fatal("undo bypassed another writer's lease")
	}
	check("work", "second\n")
	release()
	if err := app.UndoWorkspaceCheckpoint(t.Context(), undo, deps); err != nil {
		t.Fatal(err)
	}
	check("work", "first\n")
	undo.CheckpointID = checkpoints[0].ID
	if err := app.UndoWorkspaceCheckpoint(t.Context(), undo, deps); err != nil {
		t.Fatal(err)
	}
	check("work", "original\n")
	check("denied", "original\n")
	reverted, err := app.ListWorkspaceCheckpoints(req, deps)
	if err != nil || len(reverted) != 2 || reverted[0].Status != "reverted" || reverted[1].Status != "reverted" {
		t.Fatalf("restoration receipts = %+v, %v", reverted, err)
	}
}

func TestWorkspaceAPIUsesExactDirectoryNotEnclosingGuidanceRoot(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "nested")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"name":"enclosing"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "package.json"), []byte(`{"name":"exact"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(child)
	project, err := app.DiscoverProject(app.WorkspaceRequest{}, sessionruntime.WorkspaceDependencies())
	if err != nil || len(project.Packages) != 1 || project.Packages[0].Name != "exact" || project.Packages[0].Path != "." {
		t.Fatalf("exact project = %+v, %v", project, err)
	}
}
