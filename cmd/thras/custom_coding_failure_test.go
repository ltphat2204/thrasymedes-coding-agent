package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func customResponses(t *testing.T, stdout string) []obj {
	t.Helper()
	var responses []obj
	for _, record := range records(t, stdout) {
		if record["type"] == "model.response" {
			responses = append(responses, record["data"].(obj))
		}
	}
	return responses
}

func assertCustomAccounting(t *testing.T, response obj, observed string) {
	t.Helper()
	quota, _ := response["quota"].(obj)
	if quota["remaining"] != "unknown" || quota["configured_budget"] != nil {
		t.Fatal("custom account quota or configured budget must not be inferred")
	}
	limit, _ := quota["observed_limit"].(string)
	if limit != observed {
		t.Fatalf("unexpected observed limit: %q, want %q", limit, observed)
	}
}

func TestCustomContinuationStopsWithoutReplayingEffects(t *testing.T) {
	for _, tc := range []struct {
		name, observed, want string
	}{
		{"finished_without_done", "", "ended without a complete response"},
		{"http_rate_limit", "http_429", "rate limit or quota reached"},
		{"stream_rate_limit", "stream_rate_limit_exceeded", "rate limit or quota reached"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := readCodingChat(t, r)
				switch requests.Add(1) {
				case 1:
					chatCalls(w, chatCall(0, "edit", "edit_file", `{"path":"work.txt","content":"new"}`), chatCall(1, "check", "run_project_check", `{}`))
					customChoice(w, obj{}, "tool_calls")
					chatDone(w)
				case 2:
					if len(req.Messages) != 5 {
						t.Error("missing completed effects in continuation")
					} else {
						results := assertChatPair(t, req.Messages[2:], "", "edit", "check")
						check, _ := results[1]["check"].(obj)
						if results[0]["content"] == nil || check["status"] != "passed" {
							t.Error("effects did not complete before scripted failure")
						}
					}
					if tc.name == "http_rate_limit" {
						w.WriteHeader(http.StatusTooManyRequests)
						fmt.Fprintf(w, `{"error":{"message":%q}}`, customKey)
						return
					}
					// Valid new calls and finish still confer no authority without [DONE].
					chatCalls(w, chatCall(0, "pending-edit", "edit_file", `{"path":"work.txt","content":"wrong"}`),
						chatCall(1, "pending-check", "run_project_check", `{}`))
					customChoice(w, obj{}, "tool_calls")
					customEvent(w, obj{"choices": []obj{}, "usage": obj{"prompt_tokens": 41}})
					if tc.name == "stream_rate_limit" {
						customEvent(w, obj{"error": obj{"code": "rate_limit_exceeded", "message": customKey}})
						chatDone(w)
					}
				default:
					t.Error("provider request retried after a failed continuation")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			c := customCLI(t, server.URL)
			c.file("work.txt", "old")
			marker := filepath.Join(c.home, "check-runs")
			cmd := configuredCheck(customCommand(c, server.URL, "run", "--model", "custom-a", "--output", "jsonl", "Edit and check"),
				"/bin/sh", "-c", `printf 'ran\n' >> "$1"`, "check", marker)
			terminal, review, wait := startTTYCommand(t, cmd)
			for _, title := range []string{`Edit "work.txt"`, "Run project check"} {
				if !strings.Contains(review(), title) {
					t.Fatal("unexpected approval review")
				}
				if _, err := terminal.WriteString("yes\n"); err != nil {
					t.Fatal(err)
				}
			}
			stdout := wait(1)
			events := records(t, stdout)
			toolHistory(t, c, events, "failed", "approval.requested", "approval.decided", "tool.started", "tool.completed",
				"approval.requested", "approval.decided", "tool.started", "tool.completed")
			responses := customResponses(t, stdout)
			if len(responses) != 2 {
				t.Fatal("missing safe model response for the failed continuation")
			}
			last := responses[1]
			assertCustomAccounting(t, last, tc.observed)
			if tc.name != "http_rate_limit" {
				usage, _ := last["usage"].(obj)
				if last["usage_source"] != "provider-reported" || usage["input_tokens"] != float64(41) || usage["output_tokens"] != nil {
					t.Fatal("the failed stream lost reported partial usage or inferred missing fields")
				}
			}
			_, raw := c.session(events[0]["session_id"].(string))
			if !strings.Contains(stdout, tc.want) || strings.Contains(raw+stdout, customKey) || strings.Contains(raw+stdout, "pending-edit") ||
				strings.Contains(raw+stdout, "pending-check") || requests.Load() != 2 {
				t.Fatal("continuation retried, exposed a secret or pending call, or had the wrong diagnostic")
			}
			c.content("work.txt", "new")
			if got, err := os.ReadFile(marker); err != nil || string(got) != "ran\n" {
				t.Fatalf("check did not run exactly once: %v", err)
			}
			assertNoUnscriptedCustomRequest(t, c)
		})
	}
}
