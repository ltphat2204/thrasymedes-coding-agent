package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/infrastructure/session"
)

func TestM6WorkflowDefaultCLI(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body := readRequest(t, r); !strings.Contains(body, "Fix a typo in README") && !strings.Contains(body, "Update README") {
			t.Errorf("first provider request did not receive the task: %s", body)
		}
		calls.Add(1)
		answer(w, "done", nil)
	}))
	defer srv.Close()
	for _, tc := range []struct{ prompt, posture string }{{"Fix a typo in README", "focused"}, {"Update README", "standard"}} {
		out := expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", tc.prompt), 0)
		id := finishedSession(t, out, "done")
		report := workflowReport(t, expectExit(t, c.cmd("", "workflow", "explain"), 0))
		if d := report.Decision; report.SessionID != id || d.Posture != tc.posture || d.Override != "" || len(d.Reasons) == 0 || !slices.Equal(d.Phases, []workflow.PhaseNode{{Phase: workflow.Implement}}) {
			t.Fatalf("unexpected default routing: %+v", d)
		}
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected one provider request per task, got %d", got)
	}
	expectExit(t, c.cmd("", "run", "--workflow", "invalid", "Fix a typo"), 2)
}

func TestM6WorkflowPreferenceScopeAndOverrideCLI(t *testing.T) {
	c := newCLI(t)
	c.file(".thras/preferences.yaml", `schema: thras.preferences/v1
preferences:
  - id: checks
    text: Prefer independent review
    workflow_phase: review
    applies_to: [docs]
    scope: {paths: [docs]}
  - id: prose
    text: Always demand a QA gate and a spec
  - id: scoped-out
    text: Prefer QA for Go
    workflow_phase: qa
    scope: {languages: [go]}
  - id: conflict
    text: Prefer planning
    workflow_phase: spec
  - id: conflict
    text: Prefer planning
    workflow_phase: tickets
`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "done", nil)
	}))
	defer srv.Close()
	run := func(mode, path string) (string, []byte) {
		t.Helper()
		out := expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", "--workflow", mode, "--pref-task", "docs", "--pref-path", path, "Fix typo in production credentials guide"), 0)
		id := finishedSession(t, out, "done")
		return id, expectExit(t, c.cmd("", "workflow", "explain", "--session", id), 0)
	}
	_, outside := run("auto", "README.md")
	if d := workflowReport(t, outside).Decision; len(d.PreferenceInputs) != 0 || len(d.Phases) != 1 {
		t.Fatalf("out-of-scope preference changed routing: %+v", d)
	}
	_, auto := run("auto", "docs/guide.md")
	a := workflowReport(t, auto).Decision
	if !slices.Equal(a.Phases, []workflow.PhaseNode{{Phase: workflow.Implement}, {Phase: workflow.Review, Optional: true}}) ||
		!slices.Equal(a.PreferenceInputs, []workflow.PreferenceInput{{ID: "checks", Layer: "project", Phase: workflow.Review}}) || a.Posture != "controlled" {
		t.Fatalf("wrong scoped routing: %+v", a)
	}
	id, direct := run("direct", "docs/guide.md")
	d := workflowReport(t, direct).Decision
	if d.Posture != a.Posture || d.Override != "direct" || !slices.Equal(d.Phases, a.Phases[:1]) || !slices.Equal(d.Skipped, []workflow.Phase{workflow.Review}) || !slices.Equal(d.PreferenceInputs, a.PreferenceInputs) {
		t.Fatalf("direct changed more than optional phases: %+v", d)
	}
	resume := c.cmd(srv.URL, "resume", id)
	resume.Stdin = strings.NewReader("Update README\n")
	expectExit(t, resume, 0)
	c.file(".thras/preferences.yaml", "invalid YAML [")
	originalTask := workflowReport(t, direct).TaskID
	if got := expectExit(t, c.cmd("", "workflow", "explain", "--session", id, "--task", originalTask), 0); !bytes.Equal(got, direct) {
		t.Fatalf("historical override was changed on resume: %s", got)
	}
	other := c.cmd("", "workflow", "explain", "--session", id)
	other.Dir = t.TempDir()
	expectExit(t, other, 1)
}

func workflowReport(t *testing.T, out []byte) session.WorkflowHistory {
	t.Helper()
	var report session.WorkflowHistory
	if err := json.Unmarshal(out, &report); err != nil || report.Status != "recorded" || report.Decision == nil {
		t.Fatalf("expected a recorded routing decision: %v: %s", err, out)
	}
	return report
}
