package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// This fault is at the durable journal boundary, not a publication executor.
// All Git/filesystem work and all start receipts use the real adapters.
type commitReceiptFault struct {
	core.Journal
	t         *testing.T
	workspace string
	lose      bool
}

func (j commitReceiptFault) StartGate(id, kind, fingerprint string) (func(any) error, error) {
	if _, err := os.Stat(filepath.Join(j.workspace, ".git", "index.lock")); err != nil {
		j.t.Fatalf("commit start escaped index lock: %v", err)
	}
	finish, err := j.Journal.StartGate(id, kind, fingerprint)
	if err != nil {
		return nil, err
	}
	return func(outcome any) error {
		if j.lose {
			return errors.New("fixture lost durable completion")
		}
		return finish(outcome)
	}, nil
}

// Preserve the held review source capability when decorating journal storage.
func (j commitReceiptFault) EvidenceView() *core.EvidenceView {
	return j.Journal.(core.ReviewSource).EvidenceView()
}
func (j commitReceiptFault) Checkpoints() ([]values.Checkpoint, error) {
	return j.Journal.(core.ReviewSource).Checkpoints()
}

func TestGitProposalAPIExactConsentKnownFailureAndUnknownNoReplay(t *testing.T) {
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
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workspace, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("work", "old\n")
	write("other", "baseline\n")
	write("ticket.md", "Replace old with new.")
	write("AGENTS.md", "Preserve other work.")
	git("init", "-q")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.test")
	git("add", ".")
	git("commit", "-qm", "baseline")
	write("other", "user staged\n")
	git("add", "other")
	write("other", "user unstaged\n")
	write("untracked", "user untracked\n")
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
	base := git("rev-parse", "HEAD")
	indexPath := filepath.Join(workspace, ".git", "index")
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	unchanged := func() {
		t.Helper()
		got, err := os.ReadFile(indexPath)
		if err != nil || !bytes.Equal(got, index) || git("rev-parse", "HEAD") != base {
			t.Fatal("ref/index changed without successful exact publication")
		}
	}
	call := func(operation, fingerprint string) (app.Gate, error) {
		return app.CommitProposal(t.Context(), app.CommitRequest{Operation: operation, Workspace: workspace, SessionID: id, ReviewID: review, Message: "Only reviewed work", Fingerprint: fingerprint}, deps)
	}
	gate, err := call("propose", "")
	if err != nil || gate.Status != app.GatePending {
		t.Fatalf("propose %+v %v", gate, err)
	}
	unchanged()
	if _, err := call("approve", "wrong"); err == nil {
		t.Fatal("wrong fingerprint authorized commit")
	}
	unchanged()
	denied, err := call("reject", gate.Fingerprint)
	if err != nil || denied.Status != app.GateRejected {
		t.Fatalf("reject %+v %v", denied, err)
	}
	if _, err := call("approve", gate.Fingerprint); err == nil {
		t.Fatal("denied proposal ran")
	}
	unchanged()
	gate, err = call("propose", "")
	if err != nil {
		t.Fatal(err)
	}
	open := deps.OpenJournal
	lose := false
	deps.OpenJournal = func(id string, identity core.WorkspaceIdentity) (core.Journal, error) {
		journal, err := open(id, identity)
		if err != nil {
			return nil, err
		}
		return commitReceiptFault{journal, t, workspace, lose}, nil
	}
	// A known prepublication object failure must be recorded, not left unknown.
	git("config", "user.useConfigOnly", "true")
	git("config", "--unset", "user.name")
	git("config", "--unset", "user.email")
	failed, err := call("approve", gate.Fingerprint)
	var failure app.CommitOutcome
	if err == nil || failed.Status != app.GateFinished || json.Unmarshal(failed.Outcome, &failure) != nil || failure.Error == "" || failure.Commit != "" {
		t.Fatalf("known failure status=%s outcome=%s err=%v", failed.Status, failed.Outcome, err)
	}
	unchanged()
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.test")
	gate, err = call("propose", "")
	if err != nil {
		t.Fatal(err)
	}
	lose = true
	unknown, err := call("approve", gate.Fingerprint)
	if err == nil || unknown.Status != app.GateUnknown {
		t.Fatalf("lost receipt %+v %v", unknown, err)
	}
	committed := git("rev-parse", "HEAD")
	if committed == base || git("show", "HEAD:work") != "new" || git("diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD") != "work" {
		t.Fatal("wrong reviewed publication")
	}
	if git("show", ":other") != "user staged" {
		t.Fatal("unrelated staged work changed")
	}
	for path, want := range map[string]string{"other": "user unstaged\n", "untracked": "user untracked\n"} {
		got, err := os.ReadFile(filepath.Join(workspace, path))
		if err != nil || string(got) != want {
			t.Fatalf("%s changed", path)
		}
	}
	lose = false
	status, err := call("status", "")
	if err != nil || status.Status != app.GateUnknown {
		t.Fatalf("reopen %+v %v", status, err)
	}
	if _, err := call("approve", gate.Fingerprint); err == nil || !strings.Contains(err.Error(), "will not run") || git("rev-parse", "HEAD") != committed {
		t.Fatalf("unknown replay: %v", err)
	}
}
