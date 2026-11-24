package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
)

func getPlanGate(t *testing.T, raw []byte) (session.Gate, app.PlanDraft) {
	t.Helper()
	var g session.Gate
	var d app.PlanDraft
	if json.Unmarshal(raw, &g) != nil || g.Kind != app.PlanAlignmentGate || len(g.Fingerprint) != 64 || json.Unmarshal(g.Action, &d) != nil {
		t.Fatalf("missing planning action: %s", raw)
	}
	return g, d
}

func TestAdaptiveInvestigationOnly(t *testing.T) {
	c := newCLI(t)
	c.file("work.txt", "pinned observation")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, `"name":"read_file"`) || strings.Contains(body, `"type":"function","name":"edit_file"`) || !strings.Contains(body, "code-investigation planning phase") {
			t.Errorf("incorrect investigation request: %s", body)
		}
		switch calls.Add(1) {
		case 1:
			complete(w, []obj{{"type": "function_call", "call_id": "observe", "name": "read_file", "arguments": `{"path":"work.txt"}`}, editCall("forged-write", "work.txt", "forbidden")}, nil)
		case 2:
			if !strings.Contains(body, "pinned observation") || !strings.Contains(body, "planning only permits read_file") {
				t.Errorf("missing read or refusal: %s", body)
			}
			answer(w, `{"summary":"The file contains a pinned observation."}`, nil)
		default:
			t.Error("unexpected implementation or planning request")
			http.Error(w, "unexpected", 500)
		}
	}))
	defer server.Close()
	out := expectExit(t, c.cmd(server.URL, "run", "--non-interactive", "Investigate feasibility of a feature"), 0)
	if !strings.Contains(string(out), "The file contains a pinned observation.") || calls.Load() != 2 {
		t.Fatalf("missing findings: %s", out)
	}
	c.content("work.txt", "pinned observation")
}

func TestAdaptivePlanRevisionAndExistingRunner(t *testing.T) {
	c := newCLI(t)
	c.file("AGENTS.md", "first standards")
	var calls atomic.Int32
	const manifest = `{"summary":"Two vertical slices","manifest":{"standards":["AGENTS.md"],"tickets":[{"id":"second","depends_on":["first"],"acceptance":["second accepted"]},{"id":"first","acceptance":["first accepted"]}]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		require := func(part string) {
			if !strings.Contains(body, part) {
				t.Errorf("missing %q: %s", part, body)
			}
		}
		switch calls.Add(1) {
		case 1, 3:
			require("spec planning phase")
			answer(w, `{"summary":"Exact generated spec"}`, nil)
		case 2, 4:
			require("tickets planning phase")
			require("Exact generated spec")
			answer(w, manifest, nil)
		case 5:
			require("Implement only this ticket")
			require("first accepted")
			require("Exact generated spec")
			if strings.Contains(body, "second accepted") {
				t.Error("blocked ticket leaked into first work unit")
			}
			answer(w, "first done", nil)
		case 6, 8:
			require("read-only reviewer")
			require("Exact generated spec")
			require("revised standards")
			answer(w, `{"spec_compliance":"meets spec","code_quality":"looks good"}`, nil)
		case 7:
			require("Implement only this ticket")
			require("second accepted")
			require("Ticket first completed")
			answer(w, "second done", nil)
		default:
			t.Error("unexpected provider request")
			http.Error(w, "unexpected", 500)
		}
	}))
	defer server.Close()
	original, draft := getPlanGate(t, expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--non-interactive", "Implement a feature"), 3))
	id, _, _ := strings.Cut(original.ID, ":")
	if draft.Revision != 1 || len(draft.Phases) != 2 || draft.Phases[1].Output != manifest || draft.Inputs["AGENTS.md"] == "" {
		t.Fatalf("unexpected first draft: %+v", draft)
	}
	shown, _ := getPlanGate(t, expectExit(t, c.cmd("", "gate", "show", original.ID), 0))
	if shown.Fingerprint != original.Fingerprint {
		t.Fatal("inspection changed the fingerprint")
	}
	expectExit(t, c.cmd("", "gate", "approve", original.ID, original.Kind, original.Fingerprint), 0)
	c.file("AGENTS.md", "revised standards")
	expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 1)
	if calls.Load() != 2 {
		t.Fatal("stale draft started a writer")
	}
	revised, draft := getPlanGate(t, expectExit(t, c.cmd(server.URL, "resume", "--output", "jsonl", "--revise-plan", "Use the revised standards", id), 3))
	if draft.Revision != 2 || draft.Revises != original.Fingerprint || revised.Fingerprint == original.Fingerprint {
		t.Fatalf("revision not bound: %+v", draft)
	}
	expectExit(t, c.cmd("", "gate", "approve", revised.ID, revised.Kind, original.Fingerprint), 1)
	expectExit(t, c.cmd("", "gate", "approve", revised.ID, revised.Kind, revised.Fingerprint), 0)
	if calls.Load() != 4 {
		t.Fatal("approval itself started a writer")
	}
	child, qa := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 3))
	worktreeRun(t, c.cmd("", "gate", "approve", qa.ID, qa.Kind, qa.Fingerprint), 0)
	same, qa := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 3))
	if child != same {
		t.Fatal("parent resume did not reuse the runner")
	}
	expectExit(t, c.cmd("", "gate", "approve", qa.ID, qa.Kind, qa.Fingerprint), 0)
	worktreeRun(t, c.cmd(server.URL, "workflow", "resume", "--non-interactive", child), 0)
	if calls.Load() != 8 {
		t.Fatal("unexpected replay or missing work")
	}
}

func TestAdaptiveClarificationStopsLaterPhases(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.Contains(readRequest(t, r), "code-investigation planning phase") {
			t.Error("later phase ran before clarification")
		}
		answer(w, `{"clarification":"Which legacy file must remain supported?"}`, nil)
	}))
	defer server.Close()
	g, draft := getPlanGate(t, expectExit(t, c.cmd(server.URL, "run", "--output", "json", "Investigate and implement a feature"), 3))
	if draft.Clarification == "" || len(draft.Phases) != 1 {
		t.Fatalf("missing clarification: %+v", draft)
	}
	expectExit(t, c.cmd("", "gate", "approve", g.ID, g.Kind, g.Fingerprint), 1)
	if calls.Load() != 1 {
		t.Fatal("clarification invoked more work")
	}
}
