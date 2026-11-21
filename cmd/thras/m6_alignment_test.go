package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/session"
)

func TestM6AlignmentWaitsUntilAnExplicitMatchingDecision(t *testing.T) {
	const prompt = "Clarify how display names should be stored"
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if !strings.Contains(readRequest(t, r), prompt) {
			t.Error("resume lost the pinned task prompt")
		}
		answer(w, "continued after alignment", nil)
	}))
	defer server.Close()
	readGate := func(out []byte) session.Gate {
		t.Helper()
		var g session.Gate
		if err := json.Unmarshal(out, &g); err != nil || g.ID == "" || len(g.Fingerprint) != 64 {
			t.Fatalf("expected durable gate: %s (%v)", out, err)
		}
		return g
	}
	out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--non-interactive", prompt), 3)
	g := readGate(out)
	id, _, _ := strings.Cut(g.ID, ":")
	if g.Status != session.GatePending {
		t.Fatal(g.Status)
	}
	if shown := readGate(expectExit(t, c.cmd("", "gate", "show", g.ID), 0)); shown.Fingerprint != g.Fingerprint || shown.Status != g.Status {
		t.Fatalf("inspection changed the gate: %+v", shown)
	}
	output := expectExit(t, c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), 3)
	if pending := readGate(output); pending.ID != g.ID || pending.Fingerprint != g.Fingerprint || pending.Status != g.Status {
		t.Fatalf("plain resume changed the gate: %+v", pending)
	}
	for _, args := range [][]string{{"alignment", strings.Repeat("f", 64)}, {"commit", g.Fingerprint}} {
		expectExit(t, c.cmd("", "gate", "approve", g.ID, args[0], args[1]), 1)
	}
	foreign := c
	foreign.workspace = t.TempDir()
	expectExit(t, foreign.cmd("", "gate", "approve", g.ID, "alignment", g.Fingerprint), 1)
	if n := requests.Load(); n != 0 {
		t.Fatalf("unapproved inference: %d requests", n)
	}
	approved := readGate(expectExit(t, c.cmd("", "gate", "approve", g.ID, "alignment", g.Fingerprint), 0))
	if approved.Status != session.GateApproved || requests.Load() != 0 {
		t.Fatalf("decision unexpectedly started a turn: %+v", approved)
	}
	finishedSession(t, expectExit(t, c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), 0), "continued after alignment")
	expectExit(t, c.cmd("", "gate", "approve", g.ID, "alignment", g.Fingerprint), 1)
	expectExit(t, c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), 0)
	if n := requests.Load(); n != 1 {
		t.Fatalf("expected one approved turn, got %d", n)
	}
}

func TestM6SelectedTicketWorkflowDoesNotFallBackToDirect(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	var gate session.Gate
	raw := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--non-interactive", "Implement a feature for display names"), 3)
	if err := json.Unmarshal(raw, &gate); err != nil || gate.Kind != "alignment" {
		t.Fatalf("expected alignment before planning: %s (%v)", raw, err)
	}
	id, _, _ := strings.Cut(gate.ID, ":")
	expectExit(t, c.cmd("", "gate", "approve", gate.ID, gate.Kind, gate.Fingerprint), 0)
	out, stderr := worktreeRun(t, c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), 1)
	if !strings.Contains(string(out)+stderr, "thras workflow run MANIFEST") || calls.Load() != 0 {
		t.Fatalf("ticket selection silently proceeded: %s\n%s", out, stderr)
	}
}

func TestM6RejectAlignmentDoesNotContinue(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--non-interactive", "Redesign the parser"), 3)
	var g session.Gate
	if err := json.Unmarshal(out, &g); err != nil {
		t.Fatal(err)
	}
	expectExit(t, c.cmd("", "gate", "reject", g.ID, "alignment", g.Fingerprint), 0)
	id, _, _ := strings.Cut(g.ID, ":")
	expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 1)
	if requests.Load() != 0 {
		t.Fatal("rejection did not prevent inference")
	}
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
