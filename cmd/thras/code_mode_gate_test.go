//go:build darwin && cgo

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestM2BUG04IndependentGate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node.js 20+")
	}
	caseDir, err := filepath.Abs("../../evals/bug-04")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	evaluate := func(args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, node, args...)
		cmd.Dir, cmd.Env = caseDir, []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + tmp}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", args[0], err, out)
		}
		return out
	}
	var attempt struct{ Workspace, StartingRevision, NodeVersion string }
	meta := evaluate("prepare.mjs")
	if err := json.Unmarshal(meta, &attempt); err != nil || attempt.Workspace == "" || attempt.StartingRevision != "7fe4d463191f3d68f929ec4194f36838888a152a" {
		t.Fatalf("not a fresh pinned BUG-04 fixture: %s (%v)", meta, err)
	}
	// Exercise the legacy check-approval behavior with the pinned files in a plain directory.
	if err := os.Rename(filepath.Join(attempt.Workspace, ".git"), filepath.Join(tmp, "baseline.git")); err != nil {
		t.Fatal(err)
	}
	c := cliFixture{t: t, home: t.TempDir(), workspace: attempt.Workspace}
	const source = `const original = tools.read({path:"pagination.cjs"});
const tests = tools.read({path:"pagination.test.cjs"});
const missing = tools.read({path:"not-present"});
const forbidden = tools.invoke("run_project_check", {});
if (original.error || tests.error || !missing.error || !forbidden.error) throw "unexpected broker result";
const fixed = original.content.replace("Math.max(0, offset - 1)", "offset");
if (fixed === original.content) throw "starting revision did not have the expected boundary";
return tools.edit({path:"pagination.cjs",content:fixed});`
	var requests atomic.Int32
	var resultBytes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			complete(w, []obj{scriptCall("batch-fix", obj{"source": source, "script_id": ""})}, nil)
		case 2:
			assertPairedCalls(t, body, "batch-fix")
			result := toolResults(t, body)["batch-fix"].(obj)
			if receipt := result["code"].(obj); receipt["status"] != "completed" || result["error"] != nil || !strings.Contains(result["content"].(string), "approved edit applied") {
				t.Errorf("unexpected script receipt: %v", result)
			}
			resultBytes.Store(int32(codeProviderResultBytes(t, body, "batch-fix")))
			complete(w, []obj{requestCheck("direct-check")}, nil)
		case 3, 4:
			assertPairedCalls(t, body, "batch-fix", "direct-check")
			result := toolResults(t, body)["direct-check"].(obj)
			if check := result["check"].(obj); check["status"] != "passed" || check["exit_code"] != float64(0) || check["run_id"] == "" {
				t.Errorf("BUG-04 check did not pass: %v", result)
			}
			answer(w, "the direct check passed", nil)
		default:
			t.Error("unexpected extra provider turn")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	started := time.Now()
	terminal, review, wait := startTTYCommand(t, configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Fix BUG-04 with Code Mode"), node, "--test"))
	decide := func(want string) {
		t.Helper()
		if shown := review(); !strings.Contains(shown, want) {
			t.Fatalf("wrong approval: %s", shown)
		}
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	decide(`Edit "pagination.cjs"`)
	decide("Run project check")
	out := wait(0)
	id := finishedSession(t, []byte(out), "the direct check passed")
	receipt := scriptReceipts(t, out)[0]
	traceJSON := expectExit(t, c.cmd("", "trace", "show", receipt["trace_id"].(string)), 0)
	var trace obj
	if err := json.Unmarshal(traceJSON, &trace); err != nil {
		t.Fatal(err)
	}
	steps := trace["calls"].([]any)
	modelBytes := resultBytes.Load()
	if trace["source"] != source || len(steps) != 5 || modelBytes < 1 || modelBytes > 8192 {
		t.Fatalf("trace or provider byte count is wrong: %s (%d model bytes)", traceJSON, modelBytes)
	}
	want := []string{"completed", "completed", "failed", "denied", "completed"}
	for i, step := range steps {
		if step.(obj)["outcome"] != want[i] {
			t.Fatalf("nested call %d outcome: %v", i+1, step)
		}
	}
	if steps[4].(obj)["approval"] != "approved" {
		t.Fatalf("edit approval missing from trace: %v", steps[4])
	}
	verification := evaluate("verify.mjs", c.workspace)
	if !strings.Contains(string(verification), "BUG-04 verifier: PASS") {
		t.Fatalf("missing independent verifier result: %q", verification)
	}
	_, prior := c.session(id)
	var retainedBytes int
	for _, line := range strings.SplitAfter(prior, "\n") {
		var event struct{ Type string }
		if json.Unmarshal([]byte(line), &event) == nil && strings.HasPrefix(event.Type, "code.") {
			retainedBytes += len(line)
		}
	}
	resume := configuredCheck(c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id), node, "--test")
	resume.Stdin = strings.NewReader("Report the recorded result without running tools.\n")
	finishedSession(t, expectExit(t, resume, 0), "the direct check passed")
	_, after := c.session(id)
	if appended, ok := strings.CutPrefix(after, prior); !ok || strings.Contains(appended, "tool.started") || strings.Contains(appended, "code.run") {
		t.Fatalf("resume replayed an action or rewrote history: %s", appended)
	}
	t.Logf("fixture %s; %d provider requests including resume; %d model result bytes vs %d retained journal bytes (%d inspectable JSON bytes); outcomes %v; verifier PASS; %s elapsed",
		attempt.StartingRevision, requests.Load(), modelBytes, retainedBytes, len(traceJSON), want, time.Since(started).Round(time.Millisecond))
}

func scriptReceipts(t *testing.T, output string) []obj {
	t.Helper()
	var receipts []obj
	for _, e := range records(t, output) {
		if e["type"] == "tool.completed" {
			if r, ok := e["data"].(obj)["result"].(obj)["code"].(obj); ok {
				receipts = append(receipts, r)
			}
		}
	}
	if len(receipts) == 0 {
		t.Fatalf("no Code Mode tool result in %s", output)
	}
	return receipts
}

func codeProviderResultBytes(t *testing.T, body, id string) int {
	t.Helper()
	var wire struct {
		Input []struct {
			Type   string
			CallID string `json:"call_id"`
			Output any
		}
	}
	if err := json.Unmarshal([]byte(body), &wire); err != nil {
		t.Error(err)
		return 0
	}
	for _, entry := range wire.Input {
		if entry.Type == "function_call_output" && entry.CallID == id {
			output, _ := entry.Output.(string)
			return len(output)
		}
	}
	return 0
}
