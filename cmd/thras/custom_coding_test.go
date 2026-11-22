package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	pageSource = "page-start.sh"
	pageFixed  = "# Print the start offset of a one-based page.\nprintf '%s\\n' \"$(( ($1 - 1) * $2 ))\"\n"
)

type codingChatRequest struct {
	Model         string
	Stream        bool
	Messages      []obj
	Tools         []obj
	StreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

func readCodingChat(t *testing.T, r *http.Request) codingChatRequest {
	t.Helper()
	if r.Method != http.MethodPost || r.URL.RequestURI() != "/custom/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+customKey {
		t.Error("coding request did not use the selected endpoint and its scoped credential")
	}
	var request codingChatRequest
	body, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(body, &request) != nil || request.Model != "vendor/coding-model" || !request.Stream ||
		strings.Contains(string(body), customKey) || strings.Contains(string(body), testKey) {
		t.Error("invalid coding request or unredacted credential")
	}
	return request
}

func chatCall(index int, id, name, args string) obj {
	return obj{"index": index, "id": id, "type": "function", "function": obj{"name": name, "arguments": args}}
}

func chatCalls(w http.ResponseWriter, calls ...obj) {
	customChoice(w, obj{"tool_calls": calls}, nil)
}

func chatDone(w http.ResponseWriter) { fmt.Fprint(w, "data: [DONE]\n\n") }

func assertChatPair(t *testing.T, messages []obj, content string, ids ...string) []obj {
	t.Helper()
	if len(messages) != 1+len(ids) || messages[0]["role"] != "assistant" || messages[0]["content"] != content {
		t.Error("tool calls were not grouped in their assistant message")
		return make([]obj, len(ids))
	}
	calls, _ := messages[0]["tool_calls"].([]any)
	if len(calls) != len(ids) {
		t.Error("assistant message lost a tool call")
		return make([]obj, len(ids))
	}
	results := make([]obj, len(ids))
	for i, id := range ids {
		call, _ := calls[i].(obj)
		message := messages[i+1]
		result, _ := message["content"].(string)
		if call["id"] != id || call["type"] != "function" || message["role"] != "tool" || message["tool_call_id"] != id ||
			json.Unmarshal([]byte(result), &results[i]) != nil {
			t.Error("missing or misordered Chat tool call/result pair")
		}
	}
	return results
}

func TestCustomCodingFixture(t *testing.T) {
	caseDir, err := filepath.Abs("../../evals/custom-chat-coding")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(caseDir, pageSource))
	if err != nil {
		t.Fatal(err)
	}
	const prompt = "Fix the one-based page offset, then run the project check."
	const reply = "Fixed the page offset; the check passed."
	edit := editCall("edit", pageSource, pageFixed)["arguments"].(string)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := readCodingChat(t, r)
		switch requests.Add(1) {
		case 1:
			var names []string
			for _, tool := range req.Tools {
				fn, _ := tool["function"].(obj)
				if tool["type"] != "function" || fn["description"] == nil || fn["parameters"] == nil {
					t.Error("invalid Chat function declaration")
				}
				name, _ := fn["name"].(string)
				if name != "code" { // The worker is auto-offered only on verified hosts.
					names = append(names, name)
				}
			}
			slices.Sort(names)
			if !slices.Equal(names, []string{"edit_file", "list_directory", "read_evidence", "read_file", "run_project_check"}) {
				t.Errorf("unexpected direct broker declarations: %v", names)
			}
			if len(req.Messages) != 2 || req.Messages[1]["content"] != prompt {
				t.Error("missing task prompt")
			}
			chatCalls(w, chatCall(0, "read", "read_file", `{"path":"page-start.sh"}`))
			customChoice(w, obj{}, "tool_calls")
			chatDone(w)
		case 2:
			if len(req.Messages) != 4 {
				t.Error("missing read continuation")
			} else if read := assertChatPair(t, req.Messages[2:], "", "read")[0]; read["content"] != string(before) || read["error"] != nil {
				t.Error("provider did not receive the baseline source")
			}
			customChoice(w, obj{"content": "I found the offset bug."}, nil)
			// The check arrives first on the wire, but must execute after the edit.
			chatCalls(w, chatCall(1, "check", "run_project_check", "{"), chatCall(0, "edit", "edit_file", edit[:16]))
			chatCalls(w, obj{"index": 0, "function": obj{"arguments": edit[16:]}}, obj{"index": 1, "function": obj{"arguments": "}"}})
			customChoice(w, obj{}, "tool_calls")
			chatDone(w)
		case 3:
			if !req.StreamOptions.IncludeUsage {
				t.Error("the Chat request did not opt into usage reporting")
			}
			if len(req.Messages) != 7 {
				t.Error("missing editing continuation")
			} else {
				results := assertChatPair(t, req.Messages[4:], "I found the offset bug.", "edit", "check")
				check, _ := results[1]["check"].(obj)
				if results[0]["error"] != nil || results[0]["content"] == nil || check["status"] != "passed" || check["exit_code"] != float64(0) {
					t.Error("provider did not receive successful edit and check results")
				}
			}
			customChoice(w, obj{"content": reply}, "stop")
			customEvent(w, obj{"choices": []obj{}, "usage": obj{"prompt_tokens": 72, "completion_tokens": 8, "total_tokens": 80,
				"prompt_tokens_details": obj{"cached_tokens": 0}, "completion_tokens_details": obj{"reasoning_tokens": 2}}})
			chatDone(w)
		default:
			t.Error("extra scripted request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	c := customCLI(t, server.URL)
	c.file(pageSource, string(before))
	marker := filepath.Join(c.home, "check-runs")
	cmd := configuredCheck(customCommand(c, server.URL, "run", "--model", "custom-a", "--output", "jsonl", prompt),
		"/bin/sh", "-c", `printf 'ran\n' >> "$1"; [ -z "${LAB_A_KEY+x}${OPENAI_API_KEY+x}" ] && [ "$(/bin/sh ./page-start.sh 2 4)" = 4 ]`, "check", marker)
	start := time.Now()
	terminal, review, wait := startTTYCommand(t, cmd)
	for i, title := range []string{`Edit "page-start.sh"`, "Run project check"} {
		if shown := review(); !strings.Contains(shown, title) || strings.Contains(shown, customKey) {
			t.Fatalf("incorrect or unsafe approval review: %q", shown)
		}
		c.content(pageSource, []string{string(before), pageFixed}[i])
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("project check ran before approval: %v", err)
		}
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	stdout := wait(0)
	elapsed := time.Since(start)
	id := finishedSession(t, []byte(stdout), "I found the offset bug."+reply)
	steps := toolHistory(t, c, records(t, stdout), "completed", "tool.started", "tool.completed",
		"approval.requested", "approval.decided", "tool.started", "tool.completed",
		"approval.requested", "approval.decided", "tool.started", "tool.completed")
	for _, i := range []int{3, 7} {
		if steps[i]["data"].(obj)["decision"] != "approved" {
			t.Fatal("missing approval decision")
		}
	}
	responses := customResponses(t, stdout)
	if len(responses) != 3 || responses[0]["usage"] != nil || responses[0]["usage_source"] != nil {
		t.Fatal("unreported usage must not turn into a measured zero")
	}
	assertCustomAccounting(t, responses[2], "")
	usage, _ := responses[2]["usage"].(obj)
	if responses[2]["usage_source"] != "provider-reported" || usage["input_tokens"] != float64(72) || usage["output_tokens"] != float64(8) ||
		usage["total_tokens"] != float64(80) || usage["cached_tokens"] != float64(0) || usage["reasoning_tokens"] != float64(2) || usage["cache_write_tokens"] != nil {
		t.Fatal("provider accounting lost usage or inferred an unreported measurement")
	}
	_, raw := c.session(id)
	if strings.Contains(stdout+raw, customKey) || requests.Load() != 3 {
		t.Fatal("credential disclosure or unexpected request count")
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "ran\n" {
		t.Fatalf("project check did not run exactly once: %v", err)
	}
	assertNoUnscriptedCustomRequest(t, c)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	verify := exec.CommandContext(ctx, "/bin/sh", filepath.Join(caseDir, "verify.sh"), c.workspace)
	verify.Dir, verify.Env = caseDir, []string{"PATH=/usr/bin:/bin"}
	verifyStart := time.Now()
	if out, err := verify.CombinedOutput(); err != nil || string(out) != "Custom Chat coding verifier: PASS\n" {
		t.Fatalf("independent verifier failed: %v\n%s", err, out)
	}
	t.Logf("CLI %s, verifier PASS in %s; 3 model requests, 3 tools, 2 approvals", elapsed.Round(time.Millisecond), time.Since(verifyStart).Round(time.Millisecond))
}
