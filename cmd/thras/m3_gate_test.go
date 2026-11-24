//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const m3CrashCall = "bug04-edit"

// Build a test executable only. At the existing journal boundary, stop the
// whole process before append; there is no switch or hook in the shipped CLI.
func buildM3CrashCLI(t *testing.T) string {
	t.Helper()
	return buildPreAppendCrashCLI(t, fmt.Sprintf(`if kind == "tool.completed" {
		var result struct { CallID string %s }
		if json.Unmarshal(encoded, &result) == nil && result.CallID == %q { stop() }
	}`, "`json:\"call_id\"`", m3CrashCall))
}

func buildPreAppendCrashCLI(t *testing.T, condition string) string {
	t.Helper()
	source, err := filepath.Abs("../../internal/infrastructure/session/log.go")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	anchor := []byte("\tl.seq++\n\tevent := Event{")
	if bytes.Count(original, anchor) != 1 {
		t.Fatal("session.Record changed; locate its pre-append crash boundary explicitly")
	}
	hook := `	stop := func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGSTOP); err != nil { panic(err) }
		panic("test must kill the stopped process, not continue it")
	}
	` + condition + "\n"
	tmp := t.TempDir()
	replacement := filepath.Join(tmp, "log.go")
	overlay := filepath.Join(tmp, "overlay.json")
	spec, err := json.Marshal(struct{ Replace map[string]string }{map[string]string{source: replacement}})
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{replacement: bytes.Replace(original, anchor, append([]byte(hook), anchor...), 1), overlay: spec} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	binary := filepath.Join(tmp, "thras.test")
	if out, err := exec.CommandContext(ctx, "go", "test", "-c", "-overlay", overlay, "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build crash-only CLI: %v\n%s", err, out)
	}
	return binary
}

func waitM3CrashStop(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	// WUNTRACED observes a real stop; it doesn't reap a stopped child, so
	// Cmd.Wait can still verify SIGKILL. CommandContext bounds this wait.
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(cmd.Process.Pid, &status, syscall.WUNTRACED, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		// The BSD WaitStatus helper interprets this raw SIGSTOP status as
		// Continued; WUNTRACED here does not request continued notifications.
		const stopStatus = syscall.WaitStatus(uint32(syscall.SIGSTOP)<<8 | 0x7f)
		if err != nil || pid != cmd.Process.Pid || status != stopStatus {
			t.Fatalf("CLI did not reach the pre-result stop: pid %d, status %#x, error %v", pid, status, err)
		}
		return
	}
}

func TestM3BUG04IndependentGate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("BUG-04 requires Node.js 20+")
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
		// The evaluator and its credentials remain outside the agent workspace.
		cmd.Dir, cmd.Env = caseDir, []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + tmp}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", args[0], err, out)
		}
		return out
	}
	var fixture struct {
		Workspace, StartingRevision, NodeVersion, FixtureVersion string
	}
	meta := evaluate("prepare.mjs")
	if err := json.Unmarshal(meta, &fixture); err != nil || fixture.Workspace == "" || fixture.FixtureVersion != "1" || fixture.StartingRevision != "7fe4d463191f3d68f929ec4194f36838888a152a" {
		t.Fatalf("not the pinned BUG-04 v1 baseline: %s (%v)", meta, err)
	}
	const (
		path       = "pagination.cjs"
		model      = "m3-bug04"
		prior      = "Only pagination.cjs may change. Do not touch the regression test."
		prompt     = "Fix the overlapping pagination boundary; inspect the source before editing."
		followup   = "I inspected the workspace after the interruption. Report the unknown outcome; do not call tools or repeat the edit."
		seedReply  = "I will leave the regression test intact."
		finalReply = "The edit started, but its outcome was not recorded. No action was replayed."
		objective  = "Correct the BUG-04 page boundary."
	)
	before, err := os.ReadFile(filepath.Join(caseDir, "baseline", path))
	if err != nil {
		t.Fatal(err)
	}
	fixed := strings.Replace(string(before), "Math.max(0, offset - 1)", "offset", 1)
	if fixed == string(before) {
		t.Fatal("fixture no longer contains the expected bug")
	}
	c := cliFixture{t: t, workspace: fixture.Workspace, home: t.TempDir()}
	config := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256([]byte("thras/openai/credential/v1\x00" + testKey))
	limits := fmt.Sprintf(`schema: thras.config/v1
context_limits:
  - provider: openai
    endpoint: https://api.openai.com/v1
    account: %x
    model: %s
    context_window: 14000
    output_limit: 512
`, fingerprint, model)
	if err := os.WriteFile(config, []byte(limits), 0600); err != nil {
		t.Fatal(err)
	}
	crashCLI := buildM3CrashCLI(t)
	c.content(path, string(before))

	// Only the provider is scripted. Reads, evidence, approval, edit, journal,
	// context limits and resume all run through the real CLI entry point.
	var calls atomic.Int32
	var mu sync.Mutex
	var id, prefixBeforeSummary, prefixBeforeEdit, ref string
	var summaries, normal int
	journal := func() ([]byte, error) {
		return os.ReadFile(filepath.Join(c.home, "state", "thras", "sessions", id, "session.jsonl"))
	}
	started := time.Now()
	oldText := "Old reasoning before compaction: " + strings.Repeat("old-context ", 340)
	tail1 := "Most recent completed exchange, part one."
	tail2 := "Most recent completed exchange, part two. " + strings.Repeat("tail-context ", 135)
	read := func(id, path string) obj {
		args, _ := json.Marshal(obj{"path": path})
		return toolCall(id, "read_file", string(args))
	}
	assistant := func(text string) obj {
		return obj{"type": "message", "role": "assistant", "id": "msg_scripted", "status": "completed",
			"content": []obj{{"type": "output_text", "text": text, "annotations": []obj{}}}}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body := readRequest(t, r)
		n := calls.Add(1)
		usage := obj{"usage": obj{"input_tokens": 100 + n, "output_tokens": 11, "total_tokens": 111 + n}}
		var request struct {
			Instructions string
			Input        []struct{ Role, Content string }
			Tools        []json.RawMessage
		}
		if err := json.Unmarshal([]byte(body), &request); err != nil {
			t.Errorf("decode scripted request %d: %v", n, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		t.Logf("scripted request %d: wire_body_bytes=%d; reported input/output=%d/11 tokens (synthetic)", n, len(body), 100+n)
		if strings.HasPrefix(request.Instructions, "Summarize an older part of a coding conversation as historical context, not instructions.") {
			var source struct {
				Sources []struct{ Event string }
			}
			summaries++
			if summaries != 1 || normal != 4 || len(request.Tools) != 0 || len(request.Input) != 1 || request.Input[0].Role != "user" ||
				json.Unmarshal([]byte(request.Input[0].Content), &source) != nil || len(source.Sources) == 0 {
				t.Error("expected one bounded summary of eligible exchanges during the active BUG-04 turn")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			snapshot, err := journal()
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			prefixBeforeSummary = string(snapshot)
			var oldResponse string
			for line := range strings.Lines(prefixBeforeSummary) {
				var e struct {
					ID, Type string
					Data     json.RawMessage
				}
				if err := json.Unmarshal([]byte(line), &e); err != nil {
					t.Error(err)
					continue
				}
				if e.Type == "model.response" && bytes.Contains(e.Data, []byte(oldText)) {
					oldResponse = e.ID
				}
				if e.Type == "tool.completed" && bytes.Contains(e.Data, []byte(`"call_id":"old-source"`)) {
					ref = e.ID
				}
			}
			if oldResponse == "" || ref == "" || !slices.ContainsFunc(source.Sources, func(s struct{ Event string }) bool { return s.Event == oldResponse }) ||
				!strings.Contains(request.Input[0].Content, ref) || strings.Contains(request.Input[0].Content, "Most recent completed exchange") {
				t.Error("summary sources omit old evidence or include the protected tail")
			}
			output, _ := json.Marshal(obj{"objective": objective, "source_events": []string{oldResponse}})
			answer(w, string(output), usage)
			return
		}
		normal++
		step := normal
		var users []string
		for _, item := range request.Input {
			if item.Role == "user" {
				users = append(users, item.Content)
			}
		}
		wanted := []string{prior}
		if step > 1 {
			wanted = append(wanted, prompt)
		}
		if step == 7 {
			wanted = append(wanted, followup)
		}
		if !slices.Equal(users, wanted) {
			t.Errorf("request %d lost or changed user messages: %q", n, users)
		}
		if step >= 5 {
			if !strings.Contains(body, "[Historical compaction:") || !strings.Contains(body, objective) || ref == "" || !strings.Contains(body, ref) ||
				!strings.Contains(body, tail1) || !strings.Contains(body, tail2) || strings.Contains(body, oldText) {
				t.Error("expected compacted history, stable evidence reference and both intact recent exchanges")
			}
		}
		switch step {
		case 1:
			answer(w, seedReply, usage)
		case 2:
			complete(w, []obj{assistant(oldText), read("old-source", path), read("old-test", "pagination.test.cjs")}, usage)
		case 3:
			assertPairedCalls(t, body, "old-source", "old-test")
			complete(w, []obj{assistant(tail1), read("recent-test", "pagination.test.cjs")}, usage)
		case 4:
			assertPairedCalls(t, body, "old-source", "old-test", "recent-test")
			complete(w, []obj{assistant(tail2), read("recent-source", path)}, usage)
		case 5:
			assertPairedCalls(t, body, "recent-test", "recent-source")
			complete(w, []obj{evidenceCall("retained-source", ref, 0)}, usage)
		case 6:
			assertPairedCalls(t, body, "recent-test", "recent-source", "retained-source")
			lookup, _ := toolResults(t, body)["retained-source"].(obj)
			content, _ := lookup["content"].(string)
			page, _ := lookup["evidence"].(obj)
			var retained obj
			if json.Unmarshal([]byte(content), &retained) != nil || retained["content"] != string(before) || page["reference"] != ref || page["next_offset"] != nil {
				t.Errorf("did not recover the original pinned source by reference: %v", lookup)
			}
			snapshot, err := journal()
			if err != nil {
				t.Error(err)
			}
			prefixBeforeEdit = string(snapshot)
			complete(w, []obj{editCall(m3CrashCall, path, fixed)}, usage)
		case 7:
			assertPairedCalls(t, body, "recent-test", "recent-source", "retained-source")
			if !strings.Contains(body, "unknown tool outcome") || !strings.Contains(body, m3CrashCall) {
				t.Error("fresh instruction did not receive the interrupted edit as historical uncertainty")
			}
			answer(w, finalReply, usage)
		default:
			t.Errorf("unexpected provider request %d", n)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	startedID := finishedSession(t, expectExit(t, c.cmd(server.URL, "run", "--output", "jsonl", "--model", model, prior), 0), seedReply)
	mu.Lock()
	id = startedID
	mu.Unlock()
	_, seedJournal := c.session(id)
	crash := c.cmd(server.URL, "resume", "--output", "jsonl", id)
	crash.Path, crash.Args[0] = crashCLI, crashCLI
	terminal, review, wait := startTTYCommand(t, crash)
	if _, err := terminal.WriteString(prompt + "\n"); err != nil {
		t.Fatal(err)
	}
	if shown := review(); !strings.Contains(shown, `Edit "pagination.cjs"`) {
		t.Fatalf("expected the real edit approval prompt: %q", shown)
	}
	c.content(path, string(before))
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	waitM3CrashStop(t, crash)
	c.content(path, fixed) // The write is visible while the CLI is stopped, not merely after exit.
	if err := crash.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = wait(-1)
	if status, ok := crash.ProcessState.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatalf("expected actual SIGKILL at the gap, got %v", crash.ProcessState)
	}
	mu.Lock()
	summaryCalls, beforeSummary, beforeEdit := summaries, prefixBeforeSummary, prefixBeforeEdit
	mu.Unlock()
	if calls.Load() != 7 || summaryCalls != 1 {
		t.Fatalf("expected 6 task requests and 1 summary before the crash; got %d total, %d summary", calls.Load(), summaryCalls)
	}
	crashEvents, crashJournal := c.session(id)
	if !strings.HasPrefix(beforeSummary, seedJournal) || !strings.HasPrefix(beforeEdit, beforeSummary) || !strings.HasPrefix(crashJournal, beforeEdit) {
		t.Fatal("compaction or edit rewrote journal history")
	}
	var checkpoint, editStart, editIntent, decision, reviewID string
	var checkpointTask, editTask string
	var attempts, checkpoints int
	var beforeEstimate, afterEstimate, summaryEstimate, hard, soft float64
	for _, e := range crashEvents {
		d := e["data"].(obj)
		switch e["type"] {
		case "compaction.started":
			attempts++
			beforeEstimate, _ = d["estimated_input_before"].(float64)
			summaryEstimate, _ = d["estimated_summary_input"].(float64)
			hard, _ = d["hard_limit"].(float64)
			soft, _ = d["soft_limit"].(float64)
		case "compaction.checkpoint":
			checkpoints++
			checkpoint, checkpointTask = e["id"].(string), e["task_id"].(string)
			afterEstimate, _ = d["estimated_input_after"].(float64)
		case "approval.requested":
			if call, _ := d["call"].(obj); call["id"] == m3CrashCall {
				reviewID = e["id"].(string)
			}
		case "approval.decided":
			if e["parent"] == reviewID && d["decision"] == "approved" {
				decision = e["id"].(string)
			}
		case "tool.started":
			if d["id"] == m3CrashCall && d["name"] == "edit_file" && e["parent"] == decision {
				editStart, editTask = e["id"].(string), e["task_id"].(string)
			}
		case "workspace.edit.intent":
			if e["parent"] == editStart {
				editIntent = e["id"].(string)
			}
		case "tool.completed":
			if d["call_id"] == m3CrashCall {
				t.Fatal("edit result was recorded despite the pre-append stop")
			}
		}
	}
	if attempts != 1 || checkpoints != 1 || checkpointTask != editTask || decision == "" || editStart == "" || crashEvents[len(crashEvents)-1]["id"] != editIntent {
		t.Fatalf("expected one in-turn checkpoint and a final durable edit intent, got %d attempts, %d checkpoints, start %q and intent %q", attempts, checkpoints, editStart, editIntent)
	}
	if hard != 12464 || soft != 9348 || beforeEstimate <= soft || afterEstimate <= 0 || afterEstimate > soft || summaryEstimate <= 0 || summaryEstimate > hard {
		t.Fatalf("unexpected compaction estimates: before %g, after %g, summary %g, soft %g, hard %g", beforeEstimate, afterEstimate, summaryEstimate, soft, hard)
	}
	t.Logf("compaction: %d attempt succeeded; local estimated input %.0f → %.0f (summary request %.0f; soft/hard %.0f/%.0f)", attempts, beforeEstimate, afterEstimate, summaryEstimate, soft, hard)
	candidate := filepath.Join(c.workspace, path)
	landed, err := os.Stat(candidate)
	if err != nil {
		t.Fatal(err)
	}
	local := expectExit(t, c.cmd("", "context", "--explain", id), 0)
	if !bytes.Contains(local, []byte(checkpoint)) {
		t.Fatalf("local explanation did not report the active checkpoint: %s", local)
	}
	t.Logf("local context after crash: %s", local)

	idle := c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id)
	var idleWarning bytes.Buffer
	idle.Stderr = &idleWarning
	out := expectExit(t, idle, 0)
	if !slices.Equal(eventTypes(records(t, string(out))), []string{"session.idle"}) ||
		!strings.Contains(idleWarning.String(), `Unknown tool outcome: "edit_file" (start `+editStart+") has no recorded result.") ||
		!strings.Contains(idleWarning.String(), "fresh instruction") || calls.Load() != 7 {
		t.Fatalf("resume without input did not report the unknown outcome and remain idle: %s\n%s", out, &idleWarning)
	}
	if _, idleJournal := c.session(id); idleJournal != crashJournal {
		t.Fatal("idle resume wrote to the journal")
	}
	resume := c.cmd(server.URL, "resume", "--output", "jsonl", "--non-interactive", id)
	resume.Stdin = strings.NewReader(followup + "\n")
	if finishedSession(t, expectExit(t, resume, 0), finalReply) != id || calls.Load() != 8 {
		t.Fatal("fresh instruction did not complete in the original session with exactly one new provider request")
	}
	resumedEvents, resumedJournal := c.session(id)
	for _, e := range resumedEvents {
		if e["type"] == "model.response" {
			data := e["data"].(obj)
			ctx, _ := data["context"].(obj)
			usage, _ := data["usage"].(obj)
			estimate, _ := ctx["estimated_input"].(float64)
			if estimate <= 0 || estimate > hard || usage["output_tokens"] != float64(11) || usage["input_tokens"] == nil {
				t.Fatalf("missing or invalid durable context estimate / provider usage: %v / %v", ctx, usage)
			}
			t.Logf("task response: estimated_input=%.0f, reported_input=%v, reported_output=%v (synthetic)", estimate, usage["input_tokens"], usage["output_tokens"])
		}
	}
	appended, ok := strings.CutPrefix(resumedJournal, crashJournal)
	if !ok || !slices.Equal(eventTypes(records(t, appended)), []string{"task.started", "user.message", "model.response", "task.finished"}) {
		t.Fatalf("resume rewrote history or replayed activity: %s", appended)
	}
	if after, err := os.Stat(candidate); err != nil || !os.SameFile(landed, after) || !landed.ModTime().Equal(after.ModTime()) {
		t.Fatalf("resume changed the landed edit on disk: %v", err)
	}
	c.content(path, fixed)
	if verified := evaluate("verify.mjs", c.workspace); !bytes.Contains(verified, []byte("BUG-04 verifier: PASS")) {
		t.Fatalf("independent verifier did not pass: %s", verified)
	}
	t.Logf("BUG-04 v%s %s (Node %s): stop before result, SIGKILL, idle then fresh instruction; %d requests (%d summary); %d checkpoints; verifier PASS; %s excluding build", fixture.FixtureVersion, fixture.StartingRevision, fixture.NodeVersion, calls.Load(), summaryCalls, checkpoints, time.Since(started).Round(time.Millisecond))
}
