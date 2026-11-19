package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func signInCodingFixture(t *testing.T, c cliFixture, server string) {
	t.Helper()
	if out, err := c.chatGPT(server, "", "", "accounts", "login", "openai").CombinedOutput(); err != nil {
		t.Fatalf("login fixture failed: %s (%v)", out, err)
	}
}

func planCodingRequest(t *testing.T, r *http.Request) obj {
	t.Helper()
	var body obj
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Error(err)
	}
	if r.Method != "POST" || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess || body["model"] != "scripted-coding" || body["stream"] != true || body["store"] != false {
		t.Errorf("unexpected plan inference route or request: %v", body)
	}
	for _, field := range strings.Fields("background conversation max_output_tokens max_tool_calls metadata moderation multi_agent prompt prompt_cache_retention safety_identifier temperature top_logprobs top_p truncation user previous_response_id") {
		if _, present := body[field]; present {
			t.Errorf("unexpected preview field: %s", field)
		}
	}
	return body
}

func planTool(call obj) obj {
	call["namespace"] = "thras"
	return call
}

func TestChatGPTPlanLimitInStreamNeverCompletesOrDispatches(t *testing.T) {
	const limit = "subscription_sharing_usage_limit_exceeded"
	for _, kind := range []string{"error", "response.failed"} {
		t.Run(kind, func(t *testing.T) {
			c := newCLI(t)
			c.file("note.txt", "unchanged")
			var requests atomic.Int32
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				planCodingRequest(t, r)
				w.Header().Set("X-Request-ID", "req_plan_limit")
				w.Header().Set("Retry-After", "0")
				call := planTool(editCall("never-edit", "note.txt", "changed"))
				sse(w, "response.output_item.done", obj{"output_index": 0, "item": call})
				detail := obj{"code": limit, "message": "private limit detail " + planAccess}
				if kind == "response.failed" {
					sse(w, kind, obj{"response": obj{"status": "failed", "error": detail, "output": []obj{call}, "usage": obj{"input_tokens": 12, "output_tokens": 3, "total_tokens": 15}}})
				} else {
					sse(w, kind, detail)
				}
			})
			signInCodingFixture(t, c, server.URL)
			cmd := c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Update note.txt")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out := expectExit(t, cmd, 1)
			events := records(t, string(out))
			toolHistory(t, c, events, "failed")
			c.content("note.txt", "unchanged")
			var diagnostic obj
			for _, event := range events {
				if event["type"] == "model.response" {
					diagnostic = event["data"].(obj)
				}
			}
			quota, _ := diagnostic["quota"].(obj)
			if diagnostic["stop_reason"] != "error" || diagnostic["error_code"] != limit || quota["remaining"] != "unknown" || quota["observed_limit"] != "stream_"+limit ||
				quota["observed_limit_source"] != "locally-observed" || diagnostic["request_id"] != "req_plan_limit" {
				t.Fatalf("missing structured plan failure: %s", out)
			}
			if kind == "response.failed" {
				if u, ok := diagnostic["usage"].(obj); !ok || diagnostic["usage_source"] != "provider-reported" || u["total_tokens"] != float64(15) || u["input_tokens"] != float64(12) || u["output_tokens"] != float64(3) || u["cached_tokens"] != nil {
					t.Fatalf("lost reported usage or guessed missing values: %v", diagnostic)
				}
			} else if diagnostic["usage"] != nil || diagnostic["usage_source"] != nil {
				t.Fatalf("guessed unreported usage: %v", diagnostic)
			}
			text := string(out) + stderr.String()
			if requests.Load() != 1 || !strings.Contains(stderr.String(), "https://chatgpt.com/settings/usage") || !strings.Contains(stderr.String(), "plan usage limit reached") || strings.Contains(text, planAccess) || strings.Contains(text, "private limit detail") {
				t.Fatalf("unsafe plan failure or fallback: %s", text)
			}
		})
	}
}

func TestChatGPTPlanTextReportsUsageWithoutInferringQuota(t *testing.T) {
	c := newCLI(t)
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		planCodingRequest(t, r)
		answer(w, "Done.", obj{"usage": obj{"input_tokens": 12, "output_tokens": 0, "total_tokens": 12}})
	})
	signInCodingFixture(t, c, server.URL)
	cmd := c.chatGPT(server.URL, "", "", "run", "--provider", "chatgpt", "--model", "scripted-coding", "Question")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	expectExit(t, cmd, 0)
	for _, want := range []string{"provider-reported token usage", "input=12", "output=0", "quota: unknown"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("missing %q from usage diagnostics: %s", want, stderr.String())
		}
	}
}

func TestChatGPTPlanRateLimitHonorsRetryAfterWithoutRetrying(t *testing.T) {
	for _, tc := range []struct {
		name, retryAfter string
		wait             time.Duration
	}{{"short", "1", time.Second}, {"bounded", "3600", 5 * time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				planCodingRequest(t, r)
				w.Header().Set("Retry-After", tc.retryAfter)
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(obj{"error": obj{"code": "rate_limit_exceeded"}})
			})
			signInCodingFixture(t, c, server.URL)
			cmd := c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-coding", "--output", "jsonl", "Question")
			start := time.Now()
			// The subprocess has a 15s deadline, so an unbounded wait would
			// kill it instead of returning an explicit provider failure.
			out := expectExit(t, cmd, 1)
			if elapsed := time.Since(start); elapsed < tc.wait || requests.Load() != 1 {
				t.Fatalf("rate limit was not cooled down without retrying: %s, requests=%d, elapsed=%s", out, requests.Load(), elapsed)
			}
			responses := customResponses(t, string(out))
			if len(responses) != 1 {
				t.Fatalf("missing 429 diagnostic: %s", out)
			}
			quota, _ := responses[0]["quota"].(obj)
			if quota["remaining"] != "unknown" || quota["observed_limit"] != "http_429" || quota["observed_limit_source"] != "locally-observed" {
				t.Fatalf("missing limit provenance: %v", quota)
			}
			if tc.name == "bounded" {
				probe := c.chatGPT(server.URL, "", testKey, "models", "probe", "--provider", "chatgpt", "--model", "scripted-coding")
				if out, err := probe.CombinedOutput(); err == nil || requests.Load() != 1 || !strings.Contains(string(out), "quota scope is cooling down") {
					t.Fatalf("probe bypassed persisted ChatGPT app cooldown: %v\n%s", err, out)
				}
			}
		})
	}
}

func TestChatGPTToolProbeRequiresACompletedNamespacedCall(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		body := planCodingRequest(t, r)
		tools, _ := json.Marshal(body["tools"])
		if !strings.Contains(string(tools), `"type":"namespace"`) || !strings.Contains(string(tools), `"name":"thras"`) || !strings.Contains(string(tools), `"name":"probe"`) || strings.Contains(string(tools), "edit_file") {
			t.Errorf("unexpected probe tool definitions: %s", tools)
		}
		switch requests.Add(1) {
		case 1:
			answer(w, "I can talk but did not call a tool.", nil)
		case 2:
			sse(w, "error", obj{"code": "subscription_sharing_unsupported_capability", "param": "tools", "message": "private detail " + planAccess})
		case 3:
			complete(w, []obj{planTool(toolCall("probe_call", "probe", `{}`))}, nil)
		default:
			t.Error("probe unexpectedly continued or retried")
		}
	})
	signInCodingFixture(t, c, server.URL)
	for _, tc := range []struct {
		code int
		want string
	}{{1, "did not complete the probe tool call"}, {1, "does not support"}, {0, "Tool calling verified"}} {
		cmd := c.chatGPT(server.URL, "", testKey, "models", "probe", "--provider", "chatgpt", "--model", "scripted-coding")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out := expectExit(t, cmd, tc.code)
		text := string(out) + stderr.String()
		if !strings.Contains(text, tc.want) || strings.Contains(text, "private detail") || strings.Contains(text, planAccess) {
			t.Fatalf("unexpected probe result: %s", text)
		}
	}
	if requests.Load() != 3 {
		t.Fatalf("got %d inference requests; want one per explicit probe", requests.Load())
	}
}
