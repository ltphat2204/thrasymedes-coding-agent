//go:build darwin || linux

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/term"

	"thrasymedes/internal/domain/session"
)

func resumeTUIArgs(id string, extra ...string) func(*exec.Cmd) {
	return func(cmd *exec.Cmd) {
		prefix := 3 // test-executable dispatcher and --
		if os.Getenv("M9_PREFLIGHT_BINARY") != "" {
			prefix = 1
		}
		cmd.Args = append(cmd.Args[:prefix], "tui", "--resume", id, "--workflow", "direct")
		cmd.Args = append(cmd.Args, extra...)
	}
}

// Keep stdin/stdout on a real PTY even when Open refuses before entering the
// alternate screen. The refusal must not leave the terminal in raw mode.
func refusedTUIResume(t *testing.T, cmd *exec.Cmd, diagnostic string) {
	t.Helper()
	master, slave := openTestTTY(t)
	before, err := term.GetState(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, &stderr
	err = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("expected refusal %q: %v; %s", diagnostic, err, stderr.String())
	}
	after, err := term.GetState(int(master.Fd()))
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("refusal changed terminal state: %v", err)
	}
}

func TestTUIResumeRefusesBusyCLIControllerWithoutTakingOver(t *testing.T) {
	c := newCLI(t)
	id := completedRun(t, c)
	_, before := c.session(id)
	active := c.cmd("", "resume", id)
	input, err := active.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := active.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := active.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = active.Process.Kill(); _ = active.Wait() })
	if line, err := bufio.NewReader(stderr).ReadString('\n'); err != nil || !strings.Contains(line, id) {
		t.Fatalf("CLI did not acquire session: %q (%v)", line, err)
	}
	refusedTUIResume(t, c.cmd("", "tui", "--resume", id), "lock session log")
	if _, got := c.session(id); got != before {
		t.Fatal("busy refusal appended to history")
	}
	_ = input.Close()
	if err := active.Wait(); err != nil {
		t.Fatalf("competing TUI disturbed original controller: %v", err)
	}
	// Once the real controller releases ownership, reopening is allowed.
	p := startTUI(t, c, "", resumeTUIArgs(id))
	p.see("Session: " + id)
	assertResumeRefused(t, c.cmd("", "resume", id), "lock session log")
	p.keys("\x04")
	p.restored(0)
	if _, got := c.session(id); got != before {
		t.Fatal("idle ownership handoff changed history")
	}
}

func TestTUIResumeDoesNotResolveOrAdvanceHumanGate(t *testing.T) {
	for _, approve := range []bool{false, true} {
		name := "pending"
		if approve {
			name = "approved-but-not-started"
		}
		t.Run(name, func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				t.Error("reopening a human gate dispatched inference")
				answer(w, "must not run", nil)
			}))
			t.Cleanup(server.Close)
			out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--non-interactive", "Clarify parser ownership"), 3)
			var gate session.Gate
			if err := json.Unmarshal(out, &gate); err != nil || gate.ID == "" || gate.Status != session.GatePending {
				t.Fatalf("expected pending human gate: %s (%v)", out, err)
			}
			if approve {
				out = expectExit(t, c.cmd("", "gate", "approve", gate.ID, "alignment", gate.Fingerprint), 0)
				if err := json.Unmarshal(out, &gate); err != nil || gate.Status != session.GateApproved {
					t.Fatalf("expected approved gate: %s (%v)", out, err)
				}
			}
			id, _, _ := strings.Cut(gate.ID, ":")
			_, before := c.session(id)
			p := startTUI(t, c, server.URL, resumeTUIArgs(id))
			p.seeFlow("waiting for a fresh instruction")
			p.keys("\x04")
			p.restored(0)
			if _, got := c.session(id); got != before || requests.Load() != 0 {
				t.Fatal("reopening resolved or advanced a human gate")
			}
			var shown session.Gate
			out = expectExit(t, c.cmd("", "gate", "show", gate.ID), 0)
			if err := json.Unmarshal(out, &shown); err != nil || shown.Status != gate.Status || shown.Fingerprint != gate.Fingerprint {
				t.Fatalf("CLI gate inspection changed after TUI reopen: %s (%v)", out, err)
			}
		})
	}
}

func TestTUIResumeRefusesWorkspaceRouteCredentialAndCheckDrift(t *testing.T) {
	c := newCLI(t)
	id := completedRun(t, c)
	_, before := c.session(id)
	for _, args := range [][]string{
		{"--model", "different-model"},
		{"--provider", "chatgpt"},
		{"--endpoint", "https://example.invalid/v1/responses"},
	} {
		cmd := c.cmd("", append([]string{"tui", "--resume", id}, args...)...)
		refusedTUIResume(t, cmd, "model route differs")
	}
	cmd := c.cmd("", "tui", "--resume", id)
	cmd.Env = append(cmd.Env, "OPENAI_API_KEY=different-offline-key")
	refusedTUIResume(t, cmd, "credential differs")
	cmd = configuredCheck(c.cmd("", "tui", "--resume", id), projectCheckArgv("pass", "must not run")...)
	refusedTUIResume(t, cmd, "project check differs")
	foreign := c
	foreign.workspace = t.TempDir()
	refusedTUIResume(t, foreign.cmd("", "tui", "--resume", id), "workspace differs")
	if _, got := c.session(id); got != before {
		t.Fatal("refused route/workspace change appended to history")
	}
}

func TestTUIResumeKeepsPinnedChatGPTAccountAndRefusesMismatchBeforeRequests(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body obj
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess ||
			json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "pinned-plan-model" {
			t.Error("session used an unpinned account or model route")
		}
		planReply(w)
	})
	// These are isolated, scripted account adapters; no real account is read
	// or changed, and the transport refuses non-allowlisted destinations.
	loginPlan(t, c, server.URL)
	id := startPinnedPlan(t, c, server.URL)
	_, before := c.session(id)
	usePlanProcess := func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
		cmd.Env = append(cmd.Env, "OPENAI_API_KEY=")
	}
	p := startTUI(t, c, server.URL, resumeTUIArgs(id), usePlanProcess)
	p.see("pinned-plan-model")
	p.see("chatgpt")
	if _, got := c.session(id); got != before || requests.Load() != 1 {
		t.Fatal("idle reopen changed history or contacted provider")
	}
	p.keys("continue on the pinned account\r")
	p.see("Pinned plan reply")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	if requests.Load() != 2 {
		t.Fatal("continuation did not use the pinned account exactly once")
	}
	_, before = c.session(id)

	var wrongRequests atomic.Int32
	unexpected := func(w http.ResponseWriter, r *http.Request) {
		wrongRequests.Add(1)
		t.Errorf("mismatched account reached provider: %s", r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}
	other := planServer(t, "different-subject", unexpected, unexpected)
	out, err := c.chatGPT(other.URL, "", "", "accounts", "login", "openai", "--new").CombinedOutput()
	if err != nil {
		t.Fatalf("scripted second registration failed: %s (%v)", out, err)
	}
	var otherID string
	for _, field := range strings.Fields(string(out)) {
		if len(field) == 64 {
			otherID = field
			break
		}
	}
	if otherID == "" {
		t.Fatalf("second registration ID missing: %s", out)
	}
	expectExit(t, c.chatGPT(other.URL, "", "", "accounts", "use", "openai", "--account", otherID), 0)
	refusedTUIResume(t, c.chatGPT(other.URL, "", "", "tui", "--resume", id), "different ChatGPT account")
	if _, got := c.session(id); got != before || wrongRequests.Load() != 0 || requests.Load() != 2 {
		t.Fatal("account mismatch changed history, refreshed credentials, or dispatched inference")
	}
}

func TestTUIResumeDurableEditPreservesUserSentinelWithoutReplay(t *testing.T) {
	c, id := interruptedTUIEdit(t)
	_, before := c.session(id)
	c.file("file.txt", "USER SENTINEL after durable edit")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body := readRequest(t, r)
		for _, want := range []string{"approved edit applied", "durable-edit", "Summarize recorded edit only"} {
			if !strings.Contains(body, want) {
				t.Errorf("resume lost %q: %s", want, body)
			}
		}
		assertPairedCalls(t, body, "durable-edit")
		answer(w, "Recorded edit summarized; no new action.", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, resumeTUIArgs(id))
	p.seeFlow("waiting for a fresh instruction")
	c.content("file.txt", "USER SENTINEL after durable edit")
	if _, got := c.session(id); got != before || requests.Load() != 0 {
		t.Fatal("reopening alone changed history or dispatched inference")
	}
	// A fresh instruction restores the recorded outcome, not the tool action.
	p.keys("Summarize recorded edit only\r")
	p.see("Recorded edit summarized; no new action.")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("file.txt", "USER SENTINEL after durable edit")
	history, _ := c.session(id)
	for _, kind := range []string{"tool.started", "tool.completed", "workspace.edit.intent"} {
		var count int
		for _, e := range history {
			if e["type"] == kind {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("%s: got %d receipts; durable edit was replayed", kind, count)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("recovery made an automatic request")
	}
	if got := idleSession(t, "jsonl", expectExit(t, c.cmd("", "resume", "--output", "jsonl", id), 0)); got != id {
		t.Fatal("CLI could not reopen the same session")
	}
}

// Interrupt only after the provider has received the durable edit result.
// This is not simulated screen success: the private journal and file are
// inspected independently before constructing a crash-window prefix.
func interruptedTUIEdit(t *testing.T) (cliFixture, string) {
	t.Helper()
	c := newCLI(t)
	c.file("file.txt", "original")
	resultReceived := make(chan struct{})
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if rounds.Add(1) == 1 {
			complete(w, []obj{editCall("durable-edit", "file.txt", "recorded edit")}, nil)
			return
		}
		if toolResults(t, body)["durable-edit"].(obj)["error"] != nil {
			t.Error("edit did not complete")
		}
		close(resultReceived)
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("edit then wait\r")
	p.see("Review pending: durable-edit")
	p.keys("\x12")
	p.see(`+ "recorded edit"`)
	p.keys("y")
	select {
	case <-resultReceived:
	case <-time.After(5 * time.Second):
		t.Fatal("no durable edit result")
	}
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	p.restored(0)
	c.content("file.txt", "recorded edit")
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("sessions: %v (%v)", entries, err)
	}
	id := entries[0].Name()
	history, _ := c.session(id)
	var starts, results, intents int
	for _, e := range history {
		switch e["type"] {
		case "tool.started":
			starts++
		case "tool.completed":
			results++
		case "workspace.edit.intent":
			intents++
		}
	}
	if starts != 1 || results != 1 || intents != 1 {
		t.Fatalf("expected one durable edit: starts=%d results=%d intents=%d", starts, results, intents)
	}
	return c, id
}

func TestTUIResumeMissingEditResultIsUnknownAndNeverReplayed(t *testing.T) {
	c, id := interruptedTUIEdit(t)
	history, raw := c.session(id)
	lines := strings.SplitAfter(raw, "\n")
	start := ""
	for i, e := range history {
		if e["type"] == "tool.started" && e["data"].(obj)["id"] == "durable-edit" {
			start = e["id"].(string)
			raw = strings.Join(lines[:i+1], "")
			break
		}
	}
	if start == "" {
		t.Fatal("missing edit start")
	}
	// A real effect remains, but its durable result is missing. Live bytes
	// cannot prove completion, and recovery must not retry or roll it back.
	if err := os.WriteFile(c.logPath(id), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	c.file("file.txt", "USER SENTINEL after inspection")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		t.Error("opening recovery dispatched inference")
		answer(w, "must not run", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, resumeTUIArgs(id))
	p.seeFlow("Unknown tool outcome")
	p.see("edit_file")
	p.seeFlow(start)
	p.see("file.txt")
	p.seeFlow("has no recorded result")
	p.seeFlow("Inspect the workspace")
	p.keys("\x04")
	p.restored(0)
	c.content("file.txt", "USER SENTINEL after inspection")
	if _, got := c.session(id); got != raw {
		t.Fatal("reopening unknown outcome appended/replayed a tool or workspace effect")
	}
	if requests.Load() != 0 {
		t.Fatal("recovery requested inference")
	}
	// CLI reads exactly the same unknown outcome and can acquire the lease.
	var stderr strings.Builder
	cmd := c.cmd("", "resume", "--output", "jsonl", id)
	cmd.Stderr = &stderr
	if got := idleSession(t, "jsonl", expectExit(t, cmd, 0)); got != id || !strings.Contains(stderr.String(), "Unknown tool outcome") {
		t.Fatalf("CLI recovery lost unknown: %s", stderr.String())
	}
}

func TestTUIResumeCLIIdentityRouteAndContinueInCLI(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		requests.Add(1)
		if !strings.Contains(body, `"model":"saved-resume-model"`) {
			t.Error("resume switched the pinned model")
		}
		switch {
		case strings.Contains(body, "CLI third instruction"):
			for _, want := range []string{"CLI first instruction", "CLI first reply", "TUI second instruction", "TUI second reply"} {
				if !strings.Contains(body, want) {
					t.Errorf("CLI lost shared history %q: %s", want, body)
				}
			}
			answer(w, "CLI third reply", nil)
		case strings.Contains(body, "TUI second instruction"):
			if !strings.Contains(body, "CLI first reply") {
				t.Error("TUI did not receive CLI history")
			}
			answer(w, "TUI second reply", nil)
		default:
			answer(w, "CLI first reply", nil)
		}
	}))
	t.Cleanup(server.Close)
	cmd := c.cmd(server.URL, "chat", "--model", "saved-resume-model", "--workflow", "direct", "--output", "jsonl")
	cmd.Stdin = strings.NewReader("CLI first instruction\n")
	id := finishedSession(t, expectExit(t, cmd, 0), "CLI first reply")
	_, before := c.session(id)

	p := startTUI(t, c, server.URL, resumeTUIArgs(id))
	p.see("Session: " + id)
	p.see("saved-resume-model")
	p.seeFlow(c.workspace)
	if requests.Load() != 1 {
		t.Fatal("opening TUI dispatched inference")
	}
	if _, got := c.session(id); got != before {
		t.Fatal("opening TUI appended to the journal")
	}
	p.keys("TUI second instruction\r")
	p.see("TUI second reply")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)

	cmd = c.cmd(server.URL, "resume", "--workflow", "direct", "--output", "jsonl", id)
	cmd.Stdin = strings.NewReader("CLI third instruction\n")
	if got := finishedSession(t, expectExit(t, cmd, 0), "CLI third reply"); got != id {
		t.Fatal("CLI/TUI changed session identity")
	}
	if requests.Load() != 3 {
		t.Fatalf("unexpected requests: %d", requests.Load())
	}
}
