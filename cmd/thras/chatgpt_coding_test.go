package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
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
