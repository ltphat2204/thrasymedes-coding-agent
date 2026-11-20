package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChatAndResumeUsePersistedConversationAndRoute(t *testing.T) {
	c := newCLI(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, `"model":"scripted-chat-route"`) {
			t.Error("conversation switched model route")
		}
		switch {
		case strings.Contains(body, "Third instruction"):
			for _, want := range []string{"First instruction", "First reply", "Second instruction", "Second reply"} {
				if !strings.Contains(body, want) {
					t.Errorf("resume lost %q: %s", want, body)
				}
			}
			answer(w, "Third reply", nil)
		case strings.Contains(body, "Second instruction"):
			if !strings.Contains(body, "First reply") || !strings.Contains(body, "First instruction") {
				t.Errorf("chat lost context: %s", body)
			}
			answer(w, "Second reply", nil)
		default:
			answer(w, "First reply", nil)
		}
	}))
	defer server.Close()

	chat := c.cmd(server.URL, "chat", "--model", "scripted-chat-route", "--output", "jsonl")
	chat.Stdin = strings.NewReader("First instruction\n\nSecond instruction\n")
	stdout, err := chat.Output()
	if err != nil {
		t.Fatalf("chat: %v\n%s", err, stdout)
	}
	id := finishedSession(t, stdout, "First reply", "Second reply")
	resume := c.cmd(server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("Third instruction\n")
	stdout, err = resume.Output()
	if err != nil {
		t.Fatalf("resume: %v\n%s", err, stdout)
	}
	if resumed := finishedSession(t, stdout, "Third reply"); resumed != id {
		t.Fatalf("resume changed session: %q != %q", resumed, id)
	}
}

func TestChatAndResumeRestoreCompletedEffectsWithoutReplayingThem(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "before")
	argv := projectCheckArgv("pass", "original check effect")
	server := toolServer(t, "run_project_check", []obj{editCall("edit", "file.txt", "approved edit"), requestCheck("check")}, func(results obj) {
		if results["edit"].(obj)["error"] != nil || results["check"].(obj)["check"].(obj)["status"] != "passed" {
			t.Errorf("expected both tool effects: %v", results)
		}
	})
	chat := configuredCheck(c.cmd(server.URL, "chat", "--output", "jsonl"), argv...)
	terminal, review, wait := startTTYCommand(t, chat)
	_, _ = terminal.WriteString("Edit the file and run the check\n")
	for range 2 {
		review()
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	// Wait for the outcome before sending EOF; a queued EOF is also subject
	// to the terminal approval input flush.
	c.waitForFile("check.marker")
	_, _ = terminal.WriteString("\x04")
	id := finishedSession(t, []byte(wait(0)), "Tool outcome received.")
	c.content("file.txt", "approved edit")
	c.content("check.marker", "original check effect")
	c.file("file.txt", "developer's subsequent edit")
	c.file("check.marker", "developer's subsequent marker")

	followup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		for _, want := range []string{`"call_id":"edit"`, `"call_id":"check"`, "check stdout", "Tool outcome received.", "Review recorded outcomes"} {
			if !strings.Contains(body, want) {
				t.Errorf("resume lost %q: %s", want, body)
			}
		}
		assertPairedCalls(t, body, "edit", "check")
		// A *fresh* tool request still requires a fresh approval.
		complete(w, []obj{requestCheck("new-check")}, nil)
	}))
	defer followup.Close()
	resume := configuredCheck(c.cmd(followup.URL, "resume", "--output", "jsonl", "--non-interactive", id), argv...)
	resume.Stdin = strings.NewReader("Review recorded outcomes\nyes\n")
	stdout := expectExit(t, resume, 3)
	events := records(t, string(stdout))
	if events[len(events)-1]["session_id"] != id || strings.Contains(string(stdout), `"type":"tool.started"`) {
		t.Fatalf("fresh request was not blocked: %s", stdout)
	}
	c.content("file.txt", "developer's subsequent edit")
	c.content("check.marker", "developer's subsequent marker")
}

func TestResumeAfterNonInteractiveRefusalDoesNotDispatchBlockedOrPendingCalls(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "original")
	argv := projectCheckArgv("pass", "must not run")
	blocked := toolServer(t, "run_project_check", []obj{requestCheck("blocked"), editCall("pending", "file.txt", "must not apply")}, nil)
	cmd := configuredCheck(c.cmd(blocked.URL, "chat", "--output", "jsonl"), argv...)
	cmd.Stdin = strings.NewReader("Request both tools\nyes\n")
	events := records(t, string(expectExit(t, cmd, 3)))
	id := events[len(events)-1]["session_id"].(string)
	followup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		assertPairedCalls(t, body)
		for _, want := range []string{"Request both tools", "approval requires interactive input", "not started; no result recorded", "Only summarize"} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q in history: %s", want, body)
			}
		}
		answer(w, "Nothing ran.", nil)
	}))
	defer followup.Close()
	cmd = configuredCheck(c.cmd(followup.URL, "resume", "--output", "jsonl", id), argv...)
	cmd.Stdin = strings.NewReader("Only summarize\n")
	finishedSession(t, expectExit(t, cmd, 0), "Nothing ran.")
	c.content("file.txt", "original")
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
		t.Fatalf("an unapproved check ran: %v", err)
	}
}

func TestResumeReportsInterruptedStartAndWaitsForFreshInstruction(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "original")
	argv := projectCheckArgv("pass", "process left a marker")
	server := toolServer(t, "run_project_check", []obj{
		{"type": "reasoning", "id": "rs_interrupted", "encrypted_content": "opaque-interrupted", "summary": []obj{}},
		editCall("edit", "file.txt", "edit was recorded"), requestCheck("interrupted"),
	}, func(obj) {})
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Edit and run check"), argv...)
	terminal, review, wait := startTTYRun(t, cmd)
	for range 2 {
		review()
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	events := wait(0)
	id := events[len(events)-1]["session_id"].(string)
	c.content("file.txt", "edit was recorded")
	c.content("check.marker", "process left a marker")
	// Reproduce the durable prefix observed after a crash between the effect
	// and recording its result. Keep the real edit and process effects on disk.
	history, raw := c.session(id)
	lines := strings.SplitAfter(raw, "\n")
	start := ""
	for i, event := range history {
		if event["type"] == "tool.started" && event["data"].(obj)["id"] == "interrupted" {
			start = event["id"].(string)
			raw = strings.Join(lines[:i+1], "")
			break
		}
	}
	if start == "" {
		t.Fatal("missing durable check start")
	}
	if err := os.WriteFile(c.logPath(id), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	c.file("file.txt", "inspected file")
	c.file("check.marker", "inspected marker")

	var stderr strings.Builder
	idle := configuredCheck(c.cmd("", "resume", "--output", "jsonl", id), argv...)
	idle.Stderr = &stderr
	if got := idleSession(t, "jsonl", expectExit(t, idle, 0)); got != id {
		t.Fatalf("idle resume returned the wrong session ID: %q", got)
	}
	for _, want := range []string{"Unknown tool outcome", "run_project_check", start, "Inspect the workspace", "fresh instruction"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("missing %q: %s", want, stderr.String())
		}
	}
	if _, got := c.session(id); got != raw {
		t.Fatal("idle resume appended to history")
	}
	c.content("file.txt", "inspected file")
	c.content("check.marker", "inspected marker")

	followup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		assertPairedCalls(t, body)
		for _, want := range []string{"Historical tool", "approved edit applied", "unknown tool outcome", "Report what was recorded"} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q in recovered context: %s", want, body)
			}
		}
		if strings.Contains(body, "opaque-interrupted") || strings.Contains(body, `"type":"reasoning"`) {
			t.Errorf("interrupted group retained protocol metadata: %s", body)
		}
		answer(w, "Check outcome unknown.", nil)
	}))
	defer followup.Close()
	resume := configuredCheck(c.cmd(followup.URL, "resume", "--output", "jsonl", id), argv...)
	resume.Stdin = strings.NewReader("\nReport what was recorded\n")
	finishedSession(t, expectExit(t, resume, 0), "Check outcome unknown.")
	c.content("file.txt", "inspected file")
	c.content("check.marker", "inspected marker")
}

func TestResumeFailsClosedOnConcurrentWriterOrTruncatedTail(t *testing.T) {
	c := newCLI(t)
	id := completedRun(t, c)
	_, raw := c.session(id)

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
	defer func() { _ = active.Process.Kill(); _ = active.Wait() }()
	if line, err := bufio.NewReader(stderr).ReadString('\n'); err != nil || !strings.Contains(line, id) {
		t.Fatalf("active resume did not open the session: %q (%v)", line, err)
	}
	assertResumeRefused(t, c.cmd("", "resume", id), "lock session log")
	_ = input.Close()
	if err := active.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, got := c.session(id); got != raw {
		t.Fatal("concurrent resume changed the log")
	}

	// Even a syntactically valid but unterminated JSON value isn't a record.
	broken := raw + `{"frames":"require newline"}`
	if err := os.WriteFile(c.logPath(id), []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	assertResumeRefused(t, c.cmd("", "resume", id), "unterminated final record")
	if got, err := os.ReadFile(c.logPath(id)); err != nil || string(got) != broken {
		t.Fatalf("resume appended to a truncated log: %v", err)
	}
}

func TestResumeRejectsWorkspaceRouteAndProjectCheckDrift(t *testing.T) {
	c := newCLI(t)
	argv := projectCheckArgv("pass", "original check")
	id := completedRun(t, c, argv...)
	assertResumeRefused(t, c.cmd("", "resume", id), "project check differs")
	assertResumeRefused(t, configuredCheck(c.cmd("", "resume", id), projectCheckArgv("pass", "different argument")...), "project check differs")
	assertResumeRefused(t, configuredCheck(c.cmd("", "resume", "--model", "different-model", id), argv...), "model route differs")

	// With no ID, use the most recently written session. JSON formatting of
	// the same validated argv is not a config change.
	cmd := c.cmd("", "resume", "--output", "json")
	formatted, _ := json.MarshalIndent(argv, "", "  ")
	cmd.Env = append(cmd.Env, "THRAS_PROJECT_CHECK="+string(formatted))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if stdout := expectExit(t, cmd, 0); !json.Valid(stdout) || !strings.Contains(stderr.String(), id) {
		t.Fatalf("could not select the same session: %s %s", stdout, stderr.String())
	}

	if err := os.Rename(c.workspace, filepath.Join(c.home, "original-workspace")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(c.workspace, 0700); err != nil {
		t.Fatal(err)
	}
	assertResumeRefused(t, configuredCheck(c.cmd("", "resume", id), argv...), "workspace differs")
}

func TestChatInterruptAtApprovalEndsInvocationWithoutReadingAnotherTurn(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "original")
	server := editServer(t, []obj{editCall("edit", "file.txt", "must not apply")}, nil)
	cmd := c.cmd(server.URL, "chat", "--output", "jsonl")
	terminal, review, wait := startTTYRun(t, cmd)
	if _, err := terminal.WriteString("Edit the file\n"); err != nil {
		t.Fatal(err)
	}
	review()
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(130), "stopped", "approval.requested", "approval.decided", "tool.completed")
	if history[1]["data"].(obj)["decision"] != "cancelled" {
		t.Fatalf("approval was not cancelled: %v", history)
	}
	c.content("file.txt", "original")
}

func completedRun(t *testing.T, c cliFixture, argv ...string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "Finished.", nil)
	}))
	defer server.Close()
	cmd := c.cmd(server.URL, "run", "--output", "jsonl", "One turn")
	if len(argv) != 0 {
		configuredCheck(cmd, argv...)
	}
	return finishedSession(t, expectExit(t, cmd, 0), "Finished.")
}

func assertResumeRefused(t *testing.T, cmd *exec.Cmd, diagnostic string) {
	t.Helper()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Stdin = strings.NewReader("Fresh instruction must not run\n")
	expectExit(t, cmd, 1)
	if !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("expected %q, got %s", diagnostic, stderr.String())
	}
}

func (c cliFixture) logPath(id string) string {
	return filepath.Join(c.home, "state", "thras", "sessions", id, "session.jsonl")
}

func (c cliFixture) waitForFile(name string) {
	c.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(c.workspace, name)); err == nil {
			return
		}
	}
	c.t.Fatalf("%s was not created", name)
}

func assertPairedCalls(t *testing.T, body string, ids ...string) {
	t.Helper()
	var request struct {
		Input []struct {
			Type string
			ID   string `json:"call_id"`
		}
	}
	if err := json.Unmarshal([]byte(body), &request); err != nil {
		t.Error(err)
		return
	}
	var calls, outputs []string
	for _, item := range request.Input {
		switch item.Type {
		case "function_call":
			calls = append(calls, item.ID)
		case "function_call_output":
			outputs = append(outputs, item.ID)
			if !slices.Contains(calls, item.ID) {
				t.Errorf("output preceded its call: %s", body)
			}
		}
	}
	if !slices.Equal(calls, ids) || !slices.Equal(outputs, ids) {
		t.Errorf("wanted paired calls %v: %s", ids, body)
	}
}

func expectExit(t *testing.T, cmd *exec.Cmd, code int) []byte {
	t.Helper()
	stdout, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("wanted exit %d: %v\n%s", code, err, stdout)
	}
	return stdout
}

func finishedSession(t *testing.T, stdout []byte, replies ...string) string {
	t.Helper()
	id := ""
	turns := map[string]bool{}
	var count int
	for _, event := range records(t, string(stdout)) {
		if event["type"] != "task.finished" {
			continue
		}
		result := event["data"].(obj)
		session, _ := event["session_id"].(string)
		task, _ := event["task_id"].(string)
		if count >= len(replies) || result["status"] != "completed" || result["text"] != replies[count] ||
			session == "" || (id != "" && id != session) || task == "" || turns[task] {
			t.Fatalf("unexpected turn: %v", event)
		}
		id = session
		turns[task] = true
		count++
	}
	if count != len(replies) {
		t.Fatalf("expected %d completed turns, got %d: %s", len(replies), count, stdout)
	}
	return id
}
