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

func TestCustomDenialsReturnPairedResultsWithoutEffects(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := readCodingChat(t, r)
		switch requests.Add(1) {
		case 1:
			chatCalls(w, chatCall(0, "edit", "edit_file", `{"path":"work.txt","content":"new"}`), chatCall(1, "check", "run_project_check", `{}`))
			customChoice(w, obj{}, "tool_calls")
		case 2:
			if len(req.Messages) != 5 {
				t.Error("missing denial continuation")
			} else {
				for _, result := range assertChatPair(t, req.Messages[2:], "", "edit", "check") {
					if result["error"] != "action denied" {
						t.Error("provider did not receive the denial")
					}
				}
			}
			customChoice(w, obj{"content": "Both actions were denied."}, "stop")
		default:
			t.Error("unexpected request after denials")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		chatDone(w)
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
		if _, err := terminal.WriteString("no\n"); err != nil {
			t.Fatal(err)
		}
	}
	stdout := wait(0)
	finishedSession(t, []byte(stdout), "Both actions were denied.")
	steps := toolHistory(t, c, records(t, stdout), "completed", "approval.requested", "approval.decided", "tool.completed",
		"approval.requested", "approval.decided", "tool.completed")
	for _, i := range []int{1, 4} {
		if steps[i]["data"].(obj)["decision"] != "denied" {
			t.Fatal("missing denial in trace")
		}
	}
	c.content("work.txt", "old")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("denied project check ran: %v", err)
	}
	if requests.Load() != 2 {
		t.Fatal("denial outcome did not continue exactly once")
	}
	assertNoUnscriptedCustomRequest(t, c)
}

func TestCustomInvalidBatchCannotDispatchAnyCall(t *testing.T) {
	const valid = `{"path":"work.txt","content":"new"}`
	encoded := strings.Replace(customKey, "-", `\u002d`, 1)
	for _, tc := range []struct {
		name, want string
		bad        func(http.ResponseWriter)
	}{
		{"invalid_arguments", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{"unterminated":`))
		}},
		{"duplicate_id", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "first-edit", "run_project_check", `{}`))
		}},
		{"conflicting_name", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{}`))
			chatCalls(w, obj{"index": 1, "function": obj{"name": "read_file"}})
		}},
		{"out_of_range", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1<<30, "bad", "run_project_check", `{}`))
		}},
		{"overlong_arguments", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{"content":"`+strings.Repeat("x", 1<<17)+`"}`))
		}},
		{"raw_credential", "credential in a tool call", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{"key":"`+customKey+`"}`))
		}},
		{"decoded_credential_in_overwritten_value", "credential in a tool call", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{"key":"`+encoded[:12]))
			chatCalls(w, obj{"index": 1, "function": obj{"arguments": encoded[12:] + `","key":"safe"}`}})
		}},
		{"decoded_credential_in_key", "credential in a tool call", func(w http.ResponseWriter) {
			chatCalls(w, chatCall(1, "bad", "run_project_check", `{"`+encoded+`":0}`))
		}},
		{"malformed_utf8", "invalid Chat Completions stream", func(w http.ResponseWriter) {
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"\xff\"}}]}\n\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				readCodingChat(t, r)
				requests.Add(1)
				chatCalls(w, chatCall(0, "first-edit", "edit_file", valid))
				tc.bad(w)
				customChoice(w, obj{}, "tool_calls")
				chatDone(w)
			}))
			defer server.Close()
			c := customCLI(t, server.URL)
			c.file("work.txt", "old")
			marker := filepath.Join(c.home, "check-runs")
			cmd := configuredCheck(customCommand(c, server.URL, "run", "--model", "custom-a", "--output", "jsonl", "Edit and check"),
				"/bin/sh", "-c", `printf 'ran\n' >> "$1"`, "check", marker)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			stdout := string(expectExit(t, cmd, 1))
			events := records(t, stdout)
			toolHistory(t, c, events, "failed")
			_, raw := c.session(events[0]["session_id"].(string))
			all := raw + stdout + stderr.String()
			if !strings.Contains(stdout, tc.want) || strings.Contains(all, customKey) || strings.Contains(all, encoded) ||
				strings.Contains(all, "first-edit") || requests.Load() != 1 {
				t.Fatal("malformed stream exposed a secret or pending call, retried, or gave an incorrect diagnostic")
			}
			c.content("work.txt", "old")
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("malformed batch started a check: %v", err)
			}
			assertNoUnscriptedCustomRequest(t, c)
		})
	}
}

func TestCustomContinuationStopsWithoutReplayingEffects(t *testing.T) {
	for _, tc := range []struct {
		name, observed, want string
	}{
		{"repeated_completed_call", "", "repeated a tool call ID"},
		{"eof_mid_call", "", "ended without a complete response"},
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
					if tc.name == "repeated_completed_call" {
						chatCalls(w, chatCall(0, "edit", "edit_file", `{"path":"work.txt","content":"wrong"}`))
						customChoice(w, obj{}, "tool_calls")
						chatDone(w)
						return
					}
					if tc.name == "eof_mid_call" {
						chatCalls(w, chatCall(0, "pending-edit", "edit_file", `{"path":`))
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
			if message, _ := last["message"].(obj); message["items"] != nil {
				t.Fatal("failed continuation recorded replayed or otherwise non-executable tool calls")
			}
			assertCustomAccounting(t, last, tc.observed)
			if tc.name == "finished_without_done" || tc.name == "stream_rate_limit" {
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
