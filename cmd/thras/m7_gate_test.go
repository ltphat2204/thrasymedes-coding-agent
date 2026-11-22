//go:build darwin || linux

package main

import (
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

func TestDelegatedWriterCrashPreservesUnknownEdit(t *testing.T) {
	c := newCLI(t)
	c.file("work.ts", "export const n = 1;\n")
	bin := buildPreAppendCrashCLI(t, `if kind == "tool.completed" {
  var result struct { CallID string `+"`json:\"call_id\"`"+` }
  if json.Unmarshal(encoded, &result) == nil && result.CallID == "m7-crash-edit" { stop() }
 }`)
	var round atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		switch round.Add(1) {
		case 1:
			complete(w, []obj{delegateWriterCall("write scoped TypeScript", "work.ts")}, nil)
		case 2:
			complete(w, []obj{editCall("m7-crash-edit", "work.ts", "export const n = 2;\n")}, nil)
		default:
			t.Error("interrupted task contacted provider")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	cmd := c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "crash writer")
	cmd.Path, cmd.Args[0] = bin, bin
	terminal, review, wait := startTTYCommand(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	waitM3CrashStop(t, cmd)
	c.content("work.ts", "export const n = 2;\n")
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	events := records(t, wait(-1))
	if len(events) == 0 {
		t.Fatal("missing parent session")
	}
	parent := events[0]["session_id"].(string)
	raw := expectExit(t, c.cmd(server.URL, "delegate", "status", parent), 0)
	var report struct {
		Children []struct {
			ID      string `json:"session_id"`
			Status  string
			Unknown []struct{ Name, Path string } `json:"unknown_tool_outcomes"`
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil || len(report.Children) != 1 {
		t.Fatalf("interrupted child: %v %s", err, raw)
	}
	child := report.Children[0]
	if child.Status != "interrupted" || len(child.Unknown) != 1 || child.Unknown[0].Name != "edit_file" || child.Unknown[0].Path != "work.ts" {
		t.Fatalf("missing unknown writer outcome: %s", raw)
	}
	if out, err := c.cmd(server.URL, "resume", "--non-interactive", child.ID).CombinedOutput(); err == nil || !strings.Contains(string(out), "cannot be resumed") {
		t.Fatalf("interrupted writer resumed: %s (%v)", out, err)
	}
	expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", parent), 0)
	if round.Load() != 2 {
		t.Fatalf("request replay: %d", round.Load())
	}
	c.content("work.ts", "export const n = 2;\n")
	t.Logf("interrupted edit: %s", raw)

	var nextRound atomic.Int32
	replacement := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch nextRound.Add(1) {
		case 1:
			complete(w, []obj{delegateWriterCall("replace interrupted writer", "work.ts")}, nil)
		case 2:
			complete(w, []obj{editCall("m7-replacement-edit", "work.ts", "export const n = 3;\n")}, nil)
		case 3:
			if result := delegateWriterResult(t, body, "m7-replacement-edit"); result["error"] != nil {
				t.Errorf("replacement writer edit failed: %v", result)
			}
			answer(w, "replacement writer completed", nil)
		case 4:
			answer(w, "replacement parent completed", nil)
		default:
			t.Error("unexpected replacement writer request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer replacement.Close()
	terminal, review, wait = startTTYCommand(t, c.cmd(replacement.URL, "run", "--delegate", "--output", "jsonl", "verify released writer lease"))
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	finishedSession(t, []byte(wait(0)), "replacement parent completed")
	c.content("work.ts", "export const n = 3;\n")
	t.Log("replacement writer acquired the lease and applied a separately approved edit")
}

func TestM7PinnedTypeScriptGate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("M7 TypeScript fixture requires Node 22.18+")
	}
	verify, err := filepath.Abs("../../evals/m7/verify.mjs")
	if err != nil {
		t.Fatal(err)
	}
	evaluate := func(c cliFixture, phase string) ([]byte, error) {
		cmd := exec.Command(node, verify, phase, c.workspace, c.home)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + c.home}
		return cmd.CombinedOutput()
	}
	readers, writer := newCLI(t), newCLI(t)
	for _, c := range []cliFixture{readers, writer} {
		for _, phase := range []string{"prepare", "before"} {
			out, err := evaluate(c, phase)
			if err != nil {
				t.Fatalf("independent %s: %v\n%s", phase, err, out)
			}
			t.Logf("independent %s: %s", phase, out)
		}
	}
	const implementation = "export function roundCents(amount: number): number {\n  return Math.round(amount);\n}\n"
	const final = "M7 scripted run finished"
	usage := func() obj { return obj{"usage": obj{"input_tokens": 12, "output_tokens": 5, "total_tokens": 17}} }
	var arrivals atomic.Int32
	overlap := make(chan struct{})
	started := time.Now()
	reads := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch {
		case strings.Contains(body, "read gate parent"):
			if strings.Contains(body, "saw fixture") {
				answer(w, final, usage())
				return
			}
			complete(w, []obj{toolCall("parallel", "delegate", `{"explorers":[{"assignment":"inspect implementation"},{"assignment":"inspect test"}]}`)}, usage())
		case strings.Contains(body, "Math.floor") || strings.Contains(body, "rounds to the nearest"):
			answer(w, "saw fixture", usage())
		default:
			if arrivals.Add(1) == 2 {
				close(overlap)
			}
			select {
			case <-overlap:
			case <-r.Context().Done():
				t.Error("explorers did not overlap")
				return
			}
			path := "src/cents.ts"
			if strings.Contains(body, "inspect test") {
				path = "test/cents.test.mjs"
			}
			args, _ := json.Marshal(obj{"path": path})
			complete(w, []obj{toolCall("read", "read_file", string(args))}, usage())
		}
	}))
	defer reads.Close()
	readerID := finishedSession(t, expectExit(t, readers.cmd(reads.URL, "run", "--delegate", "--output", "jsonl", "read gate parent"), 0), final)
	if arrivals.Load() != 2 {
		t.Fatalf("expected synchronized overlap: %d arrivals", arrivals.Load())
	}
	out, err := evaluate(readers, "before")
	if err != nil {
		t.Fatalf("explorers changed the pinned checkout: %v\n%s", err, out)
	}
	t.Logf("read-only checkout: %s; overlap confirmed; elapsed %s", out, time.Since(started).Round(time.Millisecond))
	t.Logf("read receipts: %s", expectExit(t, readers.cmd("", "delegate", "status", readerID), 0))

	var round, mixedArrivals atomic.Int32
	mixed := make(chan struct{})
	awaitMixed := func(r *http.Request) bool {
		if mixedArrivals.Add(1) == 2 {
			close(mixed)
		}
		select {
		case <-mixed:
			return true
		case <-r.Context().Done():
			t.Error("review and explorer did not overlap")
			return false
		}
	}
	writes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, "write gate parent") && strings.Contains(body, "parallel gate observer") {
			if awaitMixed(r) {
				answer(w, "observer done", usage())
			}
			return
		}
		switch round.Add(1) {
		case 1:
			complete(w, []obj{delegateWriterCall("implement nearest cent", "src/cents.ts")}, usage())
		case 2:
			complete(w, []obj{editCall("m7-replace", "src/cents.ts", implementation)}, usage())
		case 3:
			answer(w, "implementation done", usage())
		case 4:
			result := delegateWriterResult(t, body, "dispatch-writer")
			var children []struct {
				ID string `json:"session_id"`
			}
			content, _ := result["content"].(string)
			if err := json.Unmarshal([]byte(content), &children); err != nil || len(children) != 1 || children[0].ID == "" {
				t.Error("missing writer receipt")
				w.WriteHeader(400)
				return
			}
			args, _ := json.Marshal(obj{"explorers": []obj{{"assignment": "parallel gate observer"}}, "reviewer": obj{"source_session": children[0].ID, "spec": "ticket.md", "standards": []string{"standards.md"}, "acceptance": []string{"nearest cent"}}})
			complete(w, []obj{toolCall("review", "delegate", string(args))}, usage())
		case 5:
			if !awaitMixed(r) {
				return
			}
			for _, want := range []string{"Math.round", "Math.floor", "historical", "Keep the TypeScript"} {
				if !strings.Contains(body, want) {
					t.Errorf("review missing %q", want)
				}
			}
			if strings.Contains(body, "implementation done") {
				t.Error("review inherited the writer transcript")
			}
			answer(w, `{"spec_compliance":"Nearest-cent behavior.","code_quality":"Uses standard library."}`, usage())
		case 6:
			if !strings.Contains(body, "Pinned input fingerprint: sha256:") {
				t.Error("missing review fingerprint")
			}
			answer(w, final, usage())
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(400)
		}
	}))
	defer writes.Close()
	started = time.Now()
	terminal, review, wait := startTTYCommand(t, writer.cmd(writes.URL, "run", "--delegate", "--output", "jsonl", "write gate parent"))
	if prompt := review(); !strings.Contains(prompt, "Delegated edit by") || !strings.Contains(prompt, "src/cents.ts") {
		t.Fatalf("unexpected approval: %s", prompt)
	}
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	writerParent := finishedSession(t, []byte(wait(0)), final)
	out, err = evaluate(writer, "after")
	if err != nil {
		t.Fatalf("independent after: %v\n%s", err, out)
	}
	t.Logf("writer checkout: %s; elapsed %s", out, time.Since(started).Round(time.Millisecond))
	status := expectExit(t, writer.cmd("", "delegate", "status", writerParent), 0)
	t.Logf("write receipts: %s", status)
	if !strings.Contains(string(status), `"total_tokens":119},"cost":"unknown"`) {
		t.Fatalf("expected seven requests counted once and unknown cost: %s", status)
	}
	if diff := expectExit(t, writer.cmd("", "diff", "--session", writerParent), 0); len(diff) != 0 {
		t.Fatalf("parent claimed the child patch: %s", diff)
	}
	var report struct {
		Children []struct {
			ID string `json:"session_id"`
		}
	}
	if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 3 {
		t.Fatalf("missing writer/explorer/reviewer: %v %s", err, status)
	}
	reviewReport := expectExit(t, writer.cmd("", "review", "show", report.Children[2].ID), 0)
	t.Logf("review report: %s", reviewReport)
	proposal := expectExit(t, writer.cmd("", "commit", "propose", "--session", report.Children[0].ID,
		"--review", report.Children[2].ID, "--message", "Fix nearest-cent rounding"), 3)
	if !strings.Contains(string(proposal), `"status": "WAITING_APPROVAL"`) {
		t.Fatalf("writer commit did not require a separate approval: %s", proposal)
	}
	if out, err := evaluate(writer, "after"); err != nil {
		t.Fatalf("proposal changed checkout: %v\n%s", err, out)
	}
}
