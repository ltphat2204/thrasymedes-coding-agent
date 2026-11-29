package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// Real journals/Git/review adapters; only the provider boundary is scripted.
func heldCommitFixture(t *testing.T) (*core.Session, core.Gate, func(...string) string, string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir = workspace
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	for path, text := range map[string]string{"work": "old\n", "ticket.md": "Replace old with new.", "AGENTS.md": "Keep other work separate."} {
		if err := os.WriteFile(filepath.Join(workspace, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.test")
	git("add", ".")
	git("commit", "-qm", "baseline")
	deps := sessionDependencies()
	calls := 0
	source, err := app.Open(t.Context(), app.Config{Dependencies: deps, Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-fixture", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			args, _ := json.Marshal(map[string]string{"path": "work", "content": "new\n"})
			call, _ := json.Marshal([]map[string]string{{"type": "function_call", "id": "fc_edit", "call_id": "edit", "name": "edit_file", "arguments": string(args), "status": "completed"}})
			return response(completed(string(call))), nil
		}
		return ticketModelAnswer("completed"), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	_, out, err := source.Turn(t.Context(), "Update work", func(context.Context, string) agent.Decision { return agent.Approved }, nil)
	if err != nil || out.Status != "completed" {
		t.Fatalf("turn %+v %v", out, err)
	}
	id := source.ID()
	source.Close()
	review, _, err := app.Review(t.Context(), app.ReviewRequest{Dependencies: deps, Workspace: workspace, SourceSession: id, Spec: "ticket.md", Standards: []string{"AGENTS.md"}, Model: "gpt-4.1-mini", OpenAIKey: "sk-review", Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		return ticketModelAnswer(`{"spec_compliance":"met","code_quality":"no issues"}`), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	gate, err := app.CommitProposal(t.Context(), app.CommitRequest{Operation: "propose", Workspace: workspace, SessionID: id, ReviewID: review, Message: "Reviewed only"}, deps)
	if err != nil {
		t.Fatal(err)
	}
	held, err := app.Open(t.Context(), app.Config{Dependencies: deps, Workspace: workspace, Resume: true, SessionID: id, OpenAIKey: "sk-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { held.Close() })
	return held, gate, git, workspace
}

func TestHeldWorkflowCommitRejectsMismatchedCrossActionExpiredAndCanceledResponses(t *testing.T) {
	held, gate, git, workspace := heldCommitFixture(t)
	head := git("rev-parse", "HEAD")
	indexPath := filepath.Join(workspace, ".git", "index")
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	unchanged := func() {
		t.Helper()
		got, err := os.ReadFile(indexPath)
		if err != nil || !bytes.Equal(got, index) || git("rev-parse", "HEAD") != head {
			t.Fatal("invalid response changed HEAD/index")
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*core.Gate)
	}{
		{"fingerprint", func(g *core.Gate) { g.Fingerprint = "wrong" }},
		{"gate identity", func(g *core.Gate) { g.ID += "0" }},
		{"cross action", func(g *core.Gate) { g.Kind = "push" }},
		{"action bytes", func(g *core.Gate) { g.Action = json.RawMessage(`{"message":"not reviewed"}`) }},
		{"expiry binding", func(g *core.Gate) { g.Expires = g.Expires.Add(time.Hour) }},
		{"old approval", func(g *core.Gate) { g.Status = app.GateApproved }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := gate
			tc.change(&bad)
			for _, yes := range []bool{false, true} {
				if _, err := held.ResolveCommit(t.Context(), bad, yes); err == nil {
					t.Fatal("mismatched response accepted")
				}
				unchanged()
			}
		})
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := held.ResolveCommit(canceled, gate, true); err == nil {
		t.Fatal("canceled review accepted")
	}
	unchanged()
	// Use a short-lived proposal through the journal's public storage boundary,
	// not edited persisted bytes. Wait past its actual recorded expiration.
	expired, err := held.Log.RequestGate(gate.TaskID, core.CommitGate, json.RawMessage(gate.Action), time.Now().Add(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	<-time.After(time.Until(expired.Expires) + time.Millisecond)
	if _, err := held.ResolveCommit(t.Context(), expired, true); err == nil {
		t.Fatal("expired review accepted")
	}
	unchanged()
	if _, err := held.ResolveCommit(t.Context(), gate, true); err == nil {
		t.Fatal("superseded review accepted")
	}
	unchanged()
}
