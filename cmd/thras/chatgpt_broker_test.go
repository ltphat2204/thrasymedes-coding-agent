package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatGPTDoesNotDispatchCallsWithPartialArguments(t *testing.T) {
	c := newCLI(t)
	c.file("note.txt", "before")
	var rounds atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		rounds.Add(1)
		planCodingRequest(t, r)
		good := planTool(editCall("would-edit", "note.txt", "after"))
		partial := planTool(toolCall("partial", "edit_file", `{"path":`))
		complete(w, []obj{good, partial}, nil)
	})
	signInCodingFixture(t, c, server.URL)
	cmd := c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Update note.txt")
	out := expectExit(t, cmd, 1)
	toolHistory(t, c, records(t, string(out)), "failed")
	c.content("note.txt", "before")
	if rounds.Load() != 1 {
		t.Fatal("partial call caused a continuation")
	}
}

func TestChatGPTContinuesOnTheSameRouteAfterBrokeredEditAndCheck(t *testing.T) {
	c := newCLI(t)
	c.file("note.txt", "before")
	var rounds atomic.Int32
	firstEdit := planTool(editCall("edit", "note.txt", "after"))
	secondCheck := planTool(requestCheck("check"))
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		body := planCodingRequest(t, r)
		tools, _ := json.Marshal(body["tools"])
		for _, name := range []string{"thras", "edit_file", "run_project_check"} {
			if !strings.Contains(string(tools), `"name":"`+name+`"`) {
				t.Errorf("missing %s in the tool definitions: %s", name, tools)
			}
		}
		turn := rounds.Add(1)
		switch turn {
		case 1:
			sse(w, "response.output_item.done", obj{"item": obj{"type": "reasoning", "id": "rs_local", "encrypted_content": "opaque-local-state"}})
			sse(w, "response.function_call_arguments.delta", obj{"delta": `{"path":`})
			sse(w, "response.output_item.done", obj{"item": firstEdit})
			complete(w, []obj{{"type": "reasoning", "id": "rs_local", "summary": []obj{}}, firstEdit}, nil)
			return
		case 2, 3:
			input, _ := body["input"].([]any)
			wantLen := 4
			if turn == 3 {
				wantLen = 6
			}
			if len(input) != wantLen {
				t.Errorf("unexpected stateless continuation: %v", body)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			user, reasoning, edit, editResult := input[0].(obj), input[1].(obj), input[2].(obj), input[3].(obj)
			if user["role"] != "user" || user["content"] != "Update and check note.txt" || reasoning["type"] != "reasoning" || reasoning["id"] != "rs_local" || reasoning["encrypted_content"] != "opaque-local-state" {
				t.Errorf("continuation lost the local input or opaque state: %v", input)
			}
			assertPlanToolResult(t, edit, editResult, firstEdit)
			if turn == 2 {
				complete(w, []obj{secondCheck}, nil)
				return
			}
			checkResult := assertPlanToolResult(t, input[4].(obj), input[5].(obj), secondCheck)
			if status, ok := checkResult["check"].(obj); !ok || status["status"] != "passed" || status["exit_code"] != float64(0) {
				t.Errorf("check did not pass before continuing: %v", checkResult)
			}
			answer(w, "Updated and checked.", nil)
		default:
			t.Error("unexpected retry or extra inference")
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	signInCodingFixture(t, c, server.URL)
	cmd := configuredCheck(c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Update and check note.txt"), projectCheckArgv("pass", "checked by configured process")...)
	terminal, review, wait := startTTYRun(t, cmd)
	if shown := review(); !strings.Contains(shown, "note.txt") {
		t.Fatalf("edit was not reviewed: %s", shown)
	}
	c.content("note.txt", "before")
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	if shown := review(); !strings.Contains(shown, "checked by configured process") {
		t.Fatalf("configured check was not reviewed: %s", shown)
	}
	c.content("note.txt", "after")
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
		t.Fatalf("check ran before approval: %v", err)
	}
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	history := toolHistory(t, c, events, "completed", "approval.requested", "approval.decided", "tool.started", "tool.completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	for _, i := range []int{0, 4} {
		if history[i+1]["data"].(obj)["decision"] != "approved" || history[i+1]["parent"] != history[i]["id"] || history[i+2]["parent"] != history[i+1]["id"] || history[i+3]["parent"] != history[i+2]["id"] {
			t.Fatalf("tool effect was not correlated with its approval: %v", history[i:i+4])
		}
	}
	final := events[len(events)-1]["data"].(obj)
	if rounds.Load() != 3 || final["text"] != "Updated and checked." {
		t.Fatalf("coding turn did not complete on the pinned route: %v", final)
	}
	c.content("check.marker", "checked by configured process")
}

func TestChatGPTDeniedApprovalsYieldResultsWithoutEffects(t *testing.T) {
	c := newCLI(t)
	c.file("note.txt", "before")
	var rounds atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		body := planCodingRequest(t, r)
		if rounds.Add(1) == 1 {
			complete(w, []obj{planTool(editCall("deny-edit", "note.txt", "after")), planTool(requestCheck("deny-check"))}, nil)
			return
		}
		encoded, _ := json.Marshal(body)
		results := toolResults(t, string(encoded))
		for _, id := range []string{"deny-edit", "deny-check"} {
			if result, ok := results[id].(obj); !ok || result["error"] != "action denied" {
				t.Errorf("missing denial result for %s: %v", id, results)
			}
		}
		answer(w, "Neither action was taken.", nil)
	})
	signInCodingFixture(t, c, server.URL)
	cmd := configuredCheck(c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Update note.txt and check it"), projectCheckArgv("pass", "must not run")...)
	terminal, review, wait := startTTYRun(t, cmd)
	for range 2 {
		review()
		if _, err := terminal.WriteString("no\n"); err != nil {
			t.Fatal(err)
		}
	}
	toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.completed", "approval.requested", "approval.decided", "tool.completed")
	c.content("note.txt", "before")
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) || rounds.Load() != 2 {
		t.Fatalf("denied check ran or the route repeated: %v, %d", err, rounds.Load())
	}
}

func TestChatGPTInterruptDoesNotReplayEarlierTool(t *testing.T) {
	c := newCLI(t)
	c.file("note.txt", "before")
	var rounds atomic.Int32
	continuing := make(chan struct{})
	call := planTool(editCall("edit", "note.txt", "after"))
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		planCodingRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			complete(w, []obj{call}, nil)
		case 2:
			sse(w, "response.output_item.done", obj{"item": planTool(editCall("edit", "note.txt", "replayed"))})
			close(continuing)
			<-r.Context().Done()
		default:
			t.Error("interrupted turn made another inference request")
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	signInCodingFixture(t, c, server.URL)
	cmd := c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Update note.txt")
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-continuing:
	case <-time.After(5 * time.Second):
		t.Fatal("continuation did not reach the scripted server")
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	toolHistory(t, c, wait(130), "stopped", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	c.content("note.txt", "after")
	if rounds.Load() != 2 {
		t.Fatalf("expected exactly the original request and continuation, got %d", rounds.Load())
	}
}

func assertPlanToolResult(t *testing.T, call, result, want obj) obj {
	t.Helper()
	for _, field := range []string{"type", "namespace", "call_id", "name", "arguments"} {
		if call[field] != want[field] {
			t.Errorf("continuation changed %s: got %v, want %v", field, call, want)
		}
	}
	if result["type"] != "function_call_output" || result["call_id"] != want["call_id"] {
		t.Errorf("uncorrelated tool result: %v", result)
	}
	var value obj
	if data, ok := result["output"].(string); !ok || json.Unmarshal([]byte(data), &value) != nil || value["content"] == nil || value["error"] != nil {
		t.Errorf("missing successful tool result: %v", result)
	}
	return value
}
