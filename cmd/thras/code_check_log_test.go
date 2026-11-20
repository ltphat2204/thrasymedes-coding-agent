//go:build darwin && cgo

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func checkLogCodeCall(id, source string) obj {
	args, _ := json.Marshal(obj{"source": source})
	return toolCall(id, "code", string(args))
}

func TestCodeModeCompletedCheckLogIsOwnedBoundedAndNotReplayed(t *testing.T) {
	c := newCLI(t)
	c.file("package.json", npmManifest(t, obj{"test": `echo launched >> check-count
printf 'fixture diagnostic\n'
printf '%09000d' 0
exit 7`}))

	const sameSessionSummary = "recorded failure; missing and execution refused"
	const runCode = `const log = tools.readCheckLog({run_id:%q});
if (log.check.status !== "failed" || log.check.exit_code !== 7 || !log.truncated ||
    log.content.length !== 8192 || !log.content.startsWith("fixture diagnostic\n")) throw Error("invalid log");
if (!tools.readCheckLog({run_id:%q}).error) throw Error("missing log allowed");
if (!tools.invoke("run_project_check", {name:"test"}).error) throw Error("nested execution allowed");
return "` + sameSessionSummary + `";`
	logSource := func(id string) string { return fmt.Sprintf(runCode, id, strings.Split(id, ":")[0]+":99999999") }

	var rounds atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			if !offeredCode(t, body) {
				t.Error("Code Mode was not offered by the verified macOS worker")
			}
			complete(w, []obj{npmCheckCall("check", "test")}, nil)
		case 2:
			result := toolResults(t, body)["check"].(obj)
			check, _ := result["check"].(obj)
			id, _ := check["run_id"].(string)
			if id == "" || check["status"] != "failed" || check["exit_code"] != float64(7) || result["truncated"] != true {
				t.Errorf("invalid direct check record: %v", check)
			}
			complete(w, []obj{checkLogCodeCall("log", logSource(id))}, nil)
		case 3:
			assertPairedCalls(t, body, "check", "log")
			assertCodeCheckSummary(t, body, "log", sameSessionSummary)
			answer(w, "Recorded direct failure.", nil)
		default:
			t.Error("unexpected provider round")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer first.Close()
	terminal, review, wait := startTTYRun(t, c.cmd(first.URL, "run", "--output", "jsonl", "Run a direct check then review its log"))
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	sessionID := events[len(events)-1]["session_id"].(string)
	runID := codeLogToolResult(t, events, "check")["check"].(obj)["run_id"].(string)
	traceID := codeLogToolResult(t, events, "log")["code"].(obj)["trace_id"].(string)
	calls := codeLogTraceCalls(t, c, traceID)
	if len(calls) != 3 {
		t.Fatalf("unexpected number of trace calls: %d", len(calls))
	}
	if first := calls[0].(obj); first["outcome"] != "completed" || first["result"].(obj)["check"].(obj)["status"] != "failed" {
		t.Fatal("successful lookup and recorded check failure were not distinguished in the trace")
	}
	assertCodeLogDenied(t, calls[1:])
	c.content("check-count", "launched\n")

	// Reopening the owner allows a fresh lookup without relaunching the check.
	resumed := toolServer(t, "code", []obj{checkLogCodeCall("resumed-log", logSource(runID))}, func(results obj) {
		if result := results["resumed-log"].(obj); result["content"] != sameSessionSummary || result["error"] != nil {
			t.Errorf("resume lost completed check log: %v", result)
		}
	})
	resume := c.cmd(resumed.URL, "resume", "--non-interactive", "--output", "jsonl", sessionID)
	resume.Stdin = strings.NewReader("Read completed log after resume\n")
	finishedSession(t, expectExit(t, resume, 0), "Tool outcome received.")
	c.content("check-count", "launched\n")

	// The ID is still a real, completed run, but the new session does not own it.
	const refusalSummary = "lookup denied"
	refusalSource := fmt.Sprintf(`const r = tools.readCheckLog({run_id:%q});
if (!r.error || r.check || r.content) throw Error("unexpected log access");
return %q;`, runID, refusalSummary)
	denied := func(callID string) *httptest.Server {
		return toolServer(t, "code", []obj{checkLogCodeCall(callID, refusalSource)}, func(results obj) {
			if result := results[callID].(obj); result["content"] != refusalSummary || result["error"] != nil {
				t.Errorf("unexpected log lookup: %v", result)
			}
		})
	}
	foreignOut := expectExit(t, c.cmd(denied("foreign").URL, "run", "--output", "jsonl", "Try the other session's run ID"), 0)
	foreignTrace := codeLogToolResult(t, records(t, string(foreignOut)), "foreign")["code"].(obj)["trace_id"].(string)
	assertCodeLogDenied(t, codeLogTraceCalls(t, c, foreignTrace))
	c.content("check-count", "launched\n")

	// Keep the durable prefix a crash would leave after the start but before
	// completion. The effect remains, but the record is no longer eligible.
	history, raw := c.session(sessionID)
	found := false
	for i, event := range history {
		if event["id"] == runID && event["type"] == "tool.started" {
			prefix := strings.Join(strings.SplitAfter(raw, "\n")[:i+1], "")
			if err := os.WriteFile(c.logPath(sessionID), []byte(prefix), 0600); err != nil {
				t.Fatal(err)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing check start in durable history")
	}
	incomplete := c.cmd(denied("incomplete").URL, "resume", "--output", "jsonl", sessionID)
	incomplete.Stdin = strings.NewReader("Try to read the interrupted run ID\n")
	incompleteOut := expectExit(t, incomplete, 0)
	incompleteTrace := codeLogToolResult(t, records(t, string(incompleteOut)), "incomplete")["code"].(obj)["trace_id"].(string)
	assertCodeLogDenied(t, codeLogTraceCalls(t, c, incompleteTrace))
	c.content("check-count", "launched\n")
}

func assertCodeCheckSummary(t *testing.T, body, id, want string) {
	t.Helper()
	result := toolResults(t, body)[id].(obj)
	if result["error"] != nil || result["content"] != want {
		t.Errorf("unexpected Code Mode log summary: %v", result)
	}
}

func codeLogToolResult(t *testing.T, events []obj, id string) obj {
	t.Helper()
	for _, event := range events {
		if event["type"] != "tool.completed" {
			continue
		}
		if data := event["data"].(obj); data["call_id"] == id {
			return data["result"].(obj)
		}
	}
	t.Fatalf("no completion for %s", id)
	return nil
}

func codeLogTraceCalls(t *testing.T, c cliFixture, id string) []any {
	t.Helper()
	out := expectExit(t, c.cmd("", "trace", "show", id), 0)
	var view obj
	if err := json.Unmarshal(out, &view); err != nil {
		t.Fatalf("invalid trace JSON: %s (%v)", out, err)
	}
	return view["calls"].([]any)
}

func assertCodeLogDenied(t *testing.T, calls []any) {
	t.Helper()
	if len(calls) == 0 {
		t.Fatal("trace has no refusal")
	}
	for _, call := range calls {
		if step := call.(obj); step["outcome"] != "denied" || step["result"].(obj)["check"] != nil {
			t.Errorf("trace did not refuse the nested request: %v", step)
		}
	}
}
