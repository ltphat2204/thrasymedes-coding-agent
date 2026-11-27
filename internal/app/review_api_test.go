package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

// The terminal-free caller uses the same concrete composition as the CLI;
// only the external model transport is scripted. Keep the owner journal open
// to prove review inspection does not reacquire its append lock.
func TestReviewAPIPinsAgentSnapshotsNotLiveWorkspace(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workspace, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("work", "unrelated dirty baseline\noriginal\n")
	write("ticket.md", "Replace the second line only.")
	write("AGENTS.md", "Preserve unrelated user work.")
	var calls int
	source, err := app.Open(t.Context(), app.Config{Dependencies: sessionDependencies(), Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-source", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 || calls == 3 {
			id := "edit"
			if calls == 3 {
				id = "edit-again"
			}
			args, _ := json.Marshal(map[string]string{"path": "work", "content": "unrelated dirty baseline\napproved\n"})
			call, _ := json.Marshal([]map[string]string{{"type": "function_call", "id": "fc_" + id, "call_id": id, "name": "edit_file", "arguments": string(args), "status": "completed"}})
			return response(completed(string(call))), nil
		}
		return ticketModelAnswer("implementation transcript must stay private"), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	_, out, err := source.Turn(t.Context(), "private implementation conversation", func(context.Context, string) agent.Decision { return agent.Approved }, nil)
	if err != nil || out.Status != "completed" {
		t.Fatalf("implementation: %+v, %v", out, err)
	}
	// Both unrelated changes and later user edits must stay out of pinned inputs.
	write("work", "later user edit\n")
	write("untracked", "unrelated untracked data\n")
	var reviewCalls int
	req := app.ReviewRequest{Dependencies: sessionDependencies(), Workspace: workspace, SourceSession: source.ID(), Spec: "ticket.md", Standards: []string{"AGENTS.md"}, Acceptance: []string{"Second line replaced"}, Model: "gpt-4.1-mini", OpenAIKey: "sk-review", Transport: scriptedModel(func(r *http.Request) (*http.Response, error) {
		reviewCalls++
		body := readReviewRequest(t, r)
		for _, want := range []string{"-original", "+approved", "Replace the second line only.", "Preserve unrelated user work.", "Second line replaced"} {
			if !strings.Contains(body, want) {
				t.Fatalf("review missing %q: %s", want, body)
			}
		}
		for _, private := range []string{"unrelated dirty baseline", "later user edit", "unrelated untracked data", "private implementation conversation", "implementation transcript must stay private", `"name":"edit_file"`, `"name":"read_file"`} {
			if strings.Contains(body, private) {
				t.Fatalf("review leaked %q: %s", private, body)
			}
		}
		return ticketModelAnswer(`{"spec_compliance":"Meets pinned ticket","code_quality":"Preserves user work"}`), nil
	})}
	id, report, err := app.Review(t.Context(), req)
	if err != nil || id == "" || id == source.ID() || !report.Advisory || reviewCalls != 1 {
		t.Fatalf("review: %s, %+v, %v", id, report, err)
	}
	const patch = "--- a/work\n+++ b/work\n@@ -2 +2 @@\n-original\n+approved\n"
	if report.Inputs.Patch != patch || report.Inputs.SourceSession != source.ID() || report.Inputs.SourceFinish == "" || !strings.HasPrefix(report.Fingerprint, "sha256:") {
		t.Fatalf("wrong pinned evidence: %+v", report)
	}
	var diff bytes.Buffer
	if err := app.WriteWorkspaceDiff(t.Context(), app.WorkspaceRequest{Workspace: workspace, SessionID: source.ID()}, &diff, sessionruntime.WorkspaceDependencies()); err != nil || diff.String() != patch {
		t.Fatalf("diff: %q, %v", diff.String(), err)
	}
	// Reopening/reporting must return the original pinned bytes, not repin files.
	write("ticket.md", "different ticket after review")
	shown, err := app.ShowWorkspaceReview(workspace, id, sessionDependencies())
	if err != nil || !reflect.DeepEqual(shown, report) {
		t.Fatalf("review changed on reopen: %+v, %v", shown, err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, "work"))
	if err != nil || string(got) != "later user edit\n" {
		t.Fatalf("review changed workspace: %q, %v", got, err)
	}
	// Artifact credentials must cause refusal before any model request, never
	// silently change exact evidence to a redacted snapshot.
	write("ticket.md", "Do not disclose sk-review")
	failedID, _, err := app.Review(t.Context(), req)
	if err == nil || failedID == "" || reviewCalls != 1 {
		t.Fatalf("private artifact was submitted: id=%s calls=%d err=%v", failedID, reviewCalls, err)
	}
	if _, err := app.ShowWorkspaceReview(workspace, failedID, sessionDependencies()); err == nil {
		t.Fatal("failed pinning produced a completed report")
	}
	// An intervening user edit breaks attribution even if a subsequent approved
	// agent edit happens to restore the earlier postimage.
	write("ticket.md", "Replace the second line only.")
	_, out, err = source.Turn(t.Context(), "Edit again after user changes", func(context.Context, string) agent.Decision { return agent.Approved }, nil)
	if err != nil || out.Status != "completed" {
		t.Fatalf("second implementation: %+v, %v", out, err)
	}
	if id, _, err := app.Review(t.Context(), req); err == nil || id != "" || !strings.Contains(err.Error(), "ambiguous") || reviewCalls != 1 {
		t.Fatalf("ambiguous attribution reached reviewer: id=%s calls=%d err=%v", id, reviewCalls, err)
	}
}

func readReviewRequest(t *testing.T, r *http.Request) string {
	t.Helper()
	var body bytes.Buffer
	if _, err := body.ReadFrom(r.Body); err != nil {
		t.Fatal(err)
	}
	return body.String()
}
