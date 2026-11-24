package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestM6ChangedSensitiveEditNeedsItsOwnDecision(t *testing.T) {
	c := newCLI(t)
	c.file("auth/settings.txt", "old\n")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		n := calls.Add(1)
		complete(w, []obj{editCall(fmt.Sprintf("changed-%d", n), "auth/settings.txt", fmt.Sprintf("version %d\n", n))}, nil)
	}))
	defer server.Close()
	var first session.Gate
	out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--workflow", "direct", "--non-interactive", "Update auth settings"), 3)
	if err := json.Unmarshal(out, &first); err != nil || first.Kind != "sensitive_edit" {
		t.Fatalf("controlled routing did not stop at a safety decision: %s (%v)", out, err)
	}
	id, _, _ := strings.Cut(first.ID, ":")
	expectExit(t, c.cmd("", "gate", "approve", first.ID, first.Kind, first.Fingerprint), 0)
	out = expectExit(t, c.cmd(server.URL, "resume", "--output", "json", "--non-interactive", id), 3)
	var states []session.Gate
	if err := json.Unmarshal(out, &states); err != nil || len(states) != 1 || states[0].ID == first.ID || states[0].Kind != first.Kind || string(states[0].Action) == string(first.Action) {
		t.Fatalf("different edit reused the first safety decision: %s (%v)", out, err)
	}
	c.content("auth/settings.txt", "old\n")
}

func TestM6SensitiveEditMustEscalateBeforeOrdinaryApproval(t *testing.T) {
	for _, mode := range []string{"auto", "direct"} {
		t.Run(mode, func(t *testing.T) {
			c := newCLI(t)
			c.file("auth/settings.txt", "old\n")
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				readRequest(t, r)
				if round := calls.Add(1); round <= 2 {
					complete(w, []obj{editCall(fmt.Sprintf("sensitive-edit-%d", round), "auth/settings.txt", "new\n")}, nil)
					return
				}
				answer(w, "done", nil)
			}))
			defer server.Close()
			var gate session.Gate
			out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--workflow", mode, "--non-interactive", "Update a setting"), 3)
			if err := json.Unmarshal(out, &gate); err != nil || gate.Status != session.GatePending {
				t.Fatalf("expected a mandatory gate, got %s (%v)", out, err)
			}
			id, _, _ := strings.Cut(gate.ID, ":")
			before := workflowReport(t, expectExit(t, c.cmd("", "workflow", "explain", "--session", id), 0))
			if before.Decision.Posture != "controlled" {
				t.Fatalf("posture was not escalated: %+v", before)
			}
			if strings.Contains(string(gate.Action), "settings.txt") || strings.Contains(string(gate.Action), "new\\n") {
				t.Fatalf("gate disclosed the sensitive edit: %s", gate.Action)
			}
			c.content("auth/settings.txt", "old\n")
			expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 3)
			if calls.Load() != 1 {
				t.Fatal("pending escalation contacted the provider")
			}
			expectExit(t, c.cmd("", "gate", "approve", gate.ID, gate.Kind, gate.Fingerprint), 0)
			tty, review, wait := startTTYRun(t, c.cmd(server.URL, "resume", "--output", "jsonl", id))
			if shown := review(); !strings.Contains(shown, `Edit "auth/settings.txt"`) {
				t.Fatalf("ordinary approval was not requested: %s", shown)
			}
			c.content("auth/settings.txt", "old\n")
			if _, err := tty.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			wait(0)
			c.content("auth/settings.txt", "new\n")
		})
	}
}
