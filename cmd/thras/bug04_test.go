package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBUG04ReadApproveEditApproveCheckAndResume(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("BUG-04 acceptance test requires Node.js 20+")
	}
	caseDir, err := filepath.Abs("../../evals/bug-04")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	// Prepare and grade from outside the agent workspace, with no provider credentials.
	evaluate := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, node, args...)
		cmd.Dir = caseDir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + tmp}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", args[0], err, out)
		}
		return string(out)
	}
	var attempt struct{ Workspace, StartingRevision string }
	if err := json.Unmarshal([]byte(evaluate("prepare.mjs")), &attempt); err != nil {
		t.Fatal(err)
	}
	if attempt.Workspace == "" || attempt.StartingRevision != "7fe4d463191f3d68f929ec4194f36838888a152a" {
		t.Fatalf("expected pinned BUG-04 v1 starting state, got %+v", attempt)
	}
	// This legacy check-approval regression runs in a plain directory under M6.
	if err := os.Rename(filepath.Join(attempt.Workspace, ".git"), filepath.Join(tmp, "baseline.git")); err != nil {
		t.Fatal(err)
	}
	c := cliFixture{t: t, workspace: attempt.Workspace, home: t.TempDir()}
	before, err := os.ReadFile(filepath.Join(caseDir, "baseline", "pagination.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	const fixed = `// Return a page of items in order. Page numbers start at 1 and both page
// and pageSize are positive integers. Pages past the end return an empty array.
function paginate(items, page, pageSize) {
  const start = (page - 1) * pageSize;
  return items.slice(start, start + pageSize);
}

module.exports = { paginate };
`
	const prompt = "Fix the overlapping pagination boundary. Inspect pagination.cjs, change only that file, and request the configured project check after the edit."
	const followup = "What pagination rule changed and what result was recorded for the project check? Use the session history only; do not call any tools."
	const reply = "Fixed the page start offset; the project check passed."
	const resumed = "Page starts are now (page - 1) * pageSize; the recorded check exited 0."
	checkPassed := func(result obj) {
		t.Helper()
		check, _ := result["check"].(obj)
		out, _ := result["content"].(string)
		if result["error"] != nil || check["status"] != "passed" || check["exit_code"] != float64(0) ||
			!strings.Contains(out, "the next page does not repeat the last item") || !strings.Contains(out, "pass 2") {
			t.Errorf("expected real BUG-04 check success, got %v", result)
		}
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			if !strings.Contains(body, prompt) {
				t.Error("provider did not receive the task instruction")
			}
			complete(w, []obj{toolCall("read", "read_file", `{"path":"pagination.cjs"}`)}, nil)
		case 2:
			assertPairedCalls(t, body, "read")
			read, _ := toolResults(t, body)["read"].(obj)
			if read["error"] != nil || read["content"] != string(before) {
				t.Errorf("provider did not receive the pinned source: %v", read)
			}
			complete(w, []obj{editCall("edit", "pagination.cjs", fixed)}, nil)
		case 3:
			assertPairedCalls(t, body, "read", "edit")
			edit, _ := toolResults(t, body)["edit"].(obj)
			if edit["error"] != nil || edit["content"] == nil {
				t.Errorf("provider did not receive successful edit result: %v", edit)
			}
			complete(w, []obj{requestCheck("check")}, nil)
		case 4:
			assertPairedCalls(t, body, "read", "edit", "check")
			check, _ := toolResults(t, body)["check"].(obj)
			checkPassed(check)
			answer(w, reply, nil)
		case 5:
			assertPairedCalls(t, body, "read", "edit", "check")
			check, _ := toolResults(t, body)["check"].(obj)
			checkPassed(check)
			for _, want := range []string{prompt, reply, followup} {
				if !strings.Contains(body, want) {
					t.Errorf("reopened session did not restore %q", want)
				}
			}
			answer(w, resumed, nil)
		default:
			t.Error("unexpected extra provider request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	start := time.Now()
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", prompt), node, "--test")
	terminal, review, wait := startTTYCommand(t, cmd)
	assertReview := func(wants ...string) {
		t.Helper()
		shown := review()
		for _, want := range wants {
			if !strings.Contains(shown, want) {
				t.Fatalf("review did not show %q: %q", want, shown)
			}
		}
	}
	approve := func() {
		t.Helper()
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	assertReview(`Edit "pagination.cjs"`, strconv.QuoteToASCII(c.workspace), strconv.QuoteToASCII(string(before)), strconv.QuoteToASCII(fixed))
	c.content("pagination.cjs", string(before))
	approve()
	assertReview("Run project check", strconv.QuoteToASCII(c.workspace), "argv: ["+strconv.QuoteToASCII(node)+`, "--test"]`, "not OS-sandboxed")
	c.content("pagination.cjs", fixed)
	approve()
	stdout := wait(0)
	runTime := time.Since(start)
	id := finishedSession(t, []byte(stdout), reply)
	tools := toolHistory(t, c, records(t, stdout), "completed", "tool.started", "tool.completed",
		"approval.requested", "approval.decided", "tool.started", "tool.completed",
		"approval.requested", "approval.decided", "tool.started", "tool.completed")
	for _, decision := range []obj{tools[3], tools[7]} {
		if decision["data"].(obj)["decision"] != "approved" {
			t.Fatalf("approval not recorded: %v", decision)
		}
	}
	checkPassed(tools[9]["data"].(obj)["result"].(obj))
	start = time.Now()
	if got := evaluate("verify.mjs", c.workspace); !strings.Contains(got, "BUG-04 verifier: PASS") {
		t.Fatalf("missing independent verifier result: %q", got)
	}
	verifyTime := time.Since(start)

	_, priorLog := c.session(id)
	start = time.Now()
	resume := configuredCheck(c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), node, "--test")
	resume.Stdin = strings.NewReader(followup + "\n")
	followupOutput := expectExit(t, resume, 0)
	resumeTime := time.Since(start)
	if finishedSession(t, followupOutput, resumed) != id {
		t.Fatal("follow-up created a new session")
	}
	_, log := c.session(id)
	appended, ok := strings.CutPrefix(log, priorLog)
	if !ok || !slices.Equal(eventTypes(records(t, appended)), []string{"task.started", "user.message", "model.response", "task.finished"}) {
		t.Fatalf("resume rewrote history or recorded more than a read-only follow-up: %s", followupOutput)
	}
	c.content("pagination.cjs", fixed)
	t.Logf("CLI run %s, verifier %s, CLI resume %s; %d scripted requests, 3 completed tools, 2 approvals, 0 resumed tools", runTime.Round(time.Millisecond), verifyTime.Round(time.Millisecond), resumeTime.Round(time.Millisecond), requests.Load())
}
