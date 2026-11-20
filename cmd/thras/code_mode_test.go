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

func TestCodeModeReadsAndInspectsTrace(t *testing.T) {
	c := newCLI(t)
	c.file("sample.txt", "hello worker")
	c.file(".git/HEAD", "ref: refs/heads/main\n")
	const source = `const a = tools.read({path:"sample.txt"});
const b = tools.read({path:"missing.txt"});
const shell = tools.invoke("shell", {command:"touch marker"});
const check = tools.invoke("run_project_check", {});
const git = tools.invoke("git.push", {});
if (!b.error || !shell.error || !check.error || !git.error) throw Error("policy failure");
return a.content + " " + trace.id;`
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch calls.Add(1) {
		case 1:
			if !offeredCode(t, body) {
				t.Error("verified macOS CLI did not automatically offer code")
			}
			args, _ := json.Marshal(obj{"source": source})
			complete(w, []obj{toolCall("batch", "code", string(args))}, nil)
		case 2:
			assertPairedCalls(t, body, "batch")
			result := toolResults(t, body)["batch"].(obj)
			receipt, _ := result["code"].(obj)
			traceID, _ := receipt["trace_id"].(string)
			if traceID == "" || result["content"] != "hello worker "+traceID || receipt["status"] != "completed" {
				t.Errorf("bad Code Mode result: %v", result)
			}
			answer(w, "read it", nil)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	out := expectExit(t, c.cmd(srv.URL, "run", "--non-interactive", "--output", "jsonl", "read with code"), 0)
	finishedSession(t, out, "read it")
	traceID := scriptReceipts(t, string(out))[0]["trace_id"].(string)
	traceJSON := expectExit(t, c.cmd("", "trace", "show", traceID), 0)
	var trace obj
	if err := json.Unmarshal(traceJSON, &trace); err != nil {
		t.Fatalf("invalid trace: %v\n%s", err, traceJSON)
	}
	steps, _ := trace["calls"].([]any)
	if trace["source"] != source || len(steps) != 5 {
		t.Fatalf("trace did not preserve script and calls: %s", traceJSON)
	}
	for _, i := range []int{2, 3, 4} {
		if steps[i].(obj)["outcome"] != "denied" {
			t.Errorf("forbidden call not denied: %v", steps[i])
		}
	}
	if _, err := os.Stat(filepath.Join(c.workspace, "marker")); !os.IsNotExist(err) {
		t.Errorf("forbidden shell changed the workspace: %v", err)
	}
	c.content(".git/HEAD", "ref: refs/heads/main\n")
}

func TestCodeModeLimitsAtProviderBoundary(t *testing.T) {
	c := newCLI(t)
	c.file("sample.txt", strings.Repeat("data", 2000))
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			complete(w, []obj{
				scriptCall("bytes", obj{"source": `for (let i=0;i<14;i++) tools.read({path:"sample.txt"}); return "\u003c\n\u0000é".repeat(10000);`}),
				scriptCall("calls", obj{"source": `for (let i=0;i<26;i++) tools.read({path:"sample.txt"}); return "never";`}),
			}, nil)
		case 2:
			assertPairedCalls(t, body, "bytes", "calls")
			results := toolResults(t, body)
			bounded := results["bytes"].(obj)
			if n := codeProviderResultBytes(t, body, "bytes"); n < 8000 || n > 8192 || bounded["truncated"] != true || bounded["error"] != nil {
				t.Errorf("escaped summary was not capped: %d model bytes, truncation=%v, error=%v", n, bounded["truncated"], bounded["error"])
			}
			limited := results["calls"].(obj)
			if limited["content"] != nil || !strings.Contains(limited["error"].(string), "call limit") {
				t.Errorf("26th call did not stop script: %v", limited)
			}
			answer(w, "observed bounds", nil)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	out := expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", "exercise script limits"), 0)
	finishedSession(t, out, "observed bounds")
	receipts := scriptReceipts(t, string(out))
	byteTrace := expectExit(t, c.cmd("", "trace", "show", receipts[0]["trace_id"].(string)), 0)
	if len(byteTrace) <= 100_000 {
		t.Fatalf("trace did not retain the larger per-call results: %d bytes", len(byteTrace))
	}
	trace := inspectCodeTrace(t, c, receipts[1])
	if calls := trace["calls"].([]any); trace["status"] != "failed" || len(calls) != 25 {
		t.Fatalf("limit trace recorded %d calls with status %v", len(calls), trace["status"])
	}
}

func TestCodeModePartialFailureAndExplicitReuse(t *testing.T) {
	c := newCLI(t)
	c.file("first.txt", "one")
	c.file("second.txt", "two")
	const source = `const first = tools.read({path:"first.txt"});
tools.edit({path:"first.txt",content:first.content + "!"});
tools.edit({path:"second.txt",content:"should not apply"});
throw "partial failure";`
	var requests atomic.Int32
	var originalScript atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			complete(w, []obj{scriptCall("initial", obj{"source": source})}, nil)
		case 2:
			result := toolResults(t, body)["initial"].(obj)
			receipt := result["code"].(obj)
			if edits, _ := receipt["completed_edits"].([]any); len(edits) != 1 || edits[0] != float64(2) || receipt["status"] != "failed" {
				t.Errorf("completed edit missing from failure receipt: %v", receipt)
			}
			originalScript.Store(receipt["script_id"])
			answer(w, "partial result", nil)
		case 3:
			answer(w, "no replay", nil)
		case 4:
			complete(w, []obj{scriptCall("same", obj{"script_id": originalScript.Load()})}, nil)
		case 5:
			result := toolResults(t, body)["same"].(obj)
			if receipt := result["code"].(obj); receipt["completed_edits"] != nil || receipt["status"] != "failed" {
				t.Errorf("reuse carried approval forward: %v", receipt)
			}
			answer(w, "fresh approvals denied", nil)
		case 6:
			complete(w, []obj{scriptCall("foreign", obj{"script_id": originalScript.Load()})}, nil)
		case 7:
			if result := toolResults(t, body)["foreign"].(obj); result["error"] != "saved script not found in this session" || result["code"] != nil {
				t.Errorf("another session ran a foreign script: %v", result)
			}
			answer(w, "foreign refused", nil)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	approveTwice := func(cmd *exec.Cmd, first string) string {
		t.Helper()
		terminal, review, wait := startTTYCommand(t, cmd)
		for i, decision := range []string{first, "no"} {
			want := []string{`Edit "first.txt"`, `Edit "second.txt"`}[i]
			if shown := review(); !strings.Contains(shown, want) {
				t.Fatalf("wrong review: %q", shown)
			}
			if _, err := terminal.WriteString(decision + "\n"); err != nil {
				t.Fatal(err)
			}
		}
		return wait(0)
	}
	out := approveTwice(c.cmd(srv.URL, "run", "--output", "jsonl", "run a script with separate approvals"), "yes")
	id := finishedSession(t, []byte(out), "partial result")
	firstReceipt := scriptReceipts(t, out)[0]
	assertEditTrace(t, inspectCodeTrace(t, c, firstReceipt), "completed", "denied")
	c.content("first.txt", "one!")
	c.content("second.txt", "two")

	_, prior := c.session(id)
	resume := c.cmd(srv.URL, "resume", "--output", "jsonl", "--non-interactive", id)
	resume.Stdin = strings.NewReader("Tell me what happened; do not execute anything.\n")
	finishedSession(t, expectExit(t, resume, 0), "no replay")
	_, after := c.session(id)
	if appended, ok := strings.CutPrefix(after, prior); !ok || strings.Contains(appended, "tool.started") || strings.Contains(appended, "code.run") {
		t.Fatalf("resume replayed the script or rewrote history: %s", appended)
	}
	c.content("first.txt", "one!")

	// Send an explicit reuse instruction on the TTY before reading its reviews.
	resume = c.cmd(srv.URL, "resume", "--output", "jsonl", id)
	terminal, review, wait := startTTYCommand(t, resume)
	if _, err := terminal.WriteString("Reuse the saved script.\n"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Edit "first.txt"`, `Edit "second.txt"`} {
		if shown := review(); !strings.Contains(shown, want) {
			t.Fatalf("reuse skipped a fresh approval: %s", shown)
		}
		if _, err := terminal.WriteString("no\n"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := terminal.Write([]byte{4}); err != nil { // canonical terminal EOF, after the second decision line
		t.Fatal(err)
	}
	reused := wait(0)
	finishedSession(t, []byte(reused), "fresh approvals denied")
	secondReceipt := scriptReceipts(t, reused)[0]
	if firstReceipt["script_id"] != secondReceipt["script_id"] || firstReceipt["trace_id"] == secondReceipt["trace_id"] {
		t.Fatalf("reuse did not create a fresh trace of the same source: %v %v", firstReceipt, secondReceipt)
	}
	assertEditTrace(t, inspectCodeTrace(t, c, secondReceipt), "denied", "denied")
	finishedSession(t, expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", "try the foreign script"), 0), "foreign refused")
	c.content("first.txt", "one!")
	c.content("second.txt", "two")

	// A crash snapshot retains starts but not their missing completion. A torn
	// next record must not prevent inspecting the preceding durable trace.
	snapshot := strings.SplitAfter(prior, "\n")
	for i, line := range snapshot {
		if strings.Contains(line, `"type":"code.tool.started"`) && strings.Contains(line, `"name":"edit_file"`) {
			path := filepath.Join(c.home, "state", "thras", "sessions", id, "session.jsonl")
			if err := os.WriteFile(path, []byte(strings.Join(snapshot[:i+1], "")+`{"schema_version"`), 0600); err != nil {
				t.Fatal(err)
			}
			trace := inspectCodeTrace(t, c, firstReceipt)
			steps := trace["calls"].([]any)
			if trace["status"] != "unknown" || len(steps) != 2 || steps[1].(obj)["outcome"] != "unknown" {
				t.Fatalf("interrupted approved edit was not classified unknown: %v", trace)
			}
			return
		}
	}
	t.Fatal("no approved edit start to snapshot")
}

func TestCodeModeStopsWhileAwaitingApproval(t *testing.T) {
	for _, mode := range []string{"cancelled", "timed_out"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "timed_out" && os.Getenv("THRAS_TEST_M2_DEADLINE") != "1" {
				t.Skip("set THRAS_TEST_M2_DEADLINE=1 to run the real 60-second approval deadline")
			}
			c := newCLI(t)
			c.file("file.txt", "original")
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				switch requests.Add(1) {
				case 1:
					complete(w, []obj{scriptCall("wait", obj{"source": `return tools.edit({path:"file.txt",content:"must not apply"});`})}, nil)
				case 2:
					if mode != "timed_out" || toolResults(t, body)["wait"].(obj)["code"].(obj)["status"] != mode {
						t.Error("provider received an unexpected timeout result")
					}
					answer(w, "deadline passed", nil)
				default:
					w.WriteHeader(400)
				}
			}))
			defer srv.Close()
			base := c.cmd(srv.URL, "run", "--output", "jsonl", "try editing this file")
			ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, base.Path, base.Args[1:]...)
			cmd.Dir, cmd.Env = base.Dir, base.Env
			started := time.Now()
			terminal, review, wait := startTTYCommand(t, cmd)
			review()
			exit := 0
			if mode == "cancelled" {
				exit = 130
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
			}
			out := wait(exit)
			_, _ = terminal.WriteString("yes\n") // Too late to authorize the proposal.
			c.content("file.txt", "original")
			trace := inspectCodeTrace(t, c, scriptReceipts(t, out)[0])
			steps := trace["calls"].([]any)
			if trace["status"] != mode || len(steps) != 1 || steps[0].(obj)["outcome"] != "cancelled" {
				t.Fatalf("bad stopped approval trace: %v", trace)
			}
			if elapsed := time.Since(started); mode == "timed_out" {
				if elapsed < 60*time.Second || elapsed > 68*time.Second {
					t.Fatalf("expected real 60s deadline, got %s", elapsed)
				}
				t.Logf("real approval deadline: %s, no edit applied", elapsed.Round(time.Millisecond))
			}
		})
	}
}

func assertEditTrace(t *testing.T, trace obj, first, second string) {
	t.Helper()
	steps := trace["calls"].([]any)
	if len(steps) != 3 || steps[1].(obj)["outcome"] != first || steps[2].(obj)["outcome"] != second {
		t.Fatalf("trace did not preserve edit outcomes: %v", trace)
	}
}

func inspectCodeTrace(t *testing.T, c cliFixture, receipt obj) obj {
	t.Helper()
	out := expectExit(t, c.cmd("", "trace", "show", receipt["trace_id"].(string)), 0)
	var trace obj
	if err := json.Unmarshal(out, &trace); err != nil {
		t.Fatalf("invalid trace JSON: %v\n%s", err, out)
	}
	return trace
}
