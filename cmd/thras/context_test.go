package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestContextLimitsUseExactCustomEndpoint(t *testing.T) {
	var lowCalls, highCalls atomic.Int32
	server := func(calls *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			customChoice(w, obj{"content": "fit"}, "stop")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
	}
	low, high := server(&lowCalls), server(&highCalls)
	defer low.Close()
	defer high.Close()
	c := customCLI(t, low.URL)
	config := fmt.Sprintf(`schema: thras.config/v1
providers:
  lab-a: {kind: openai-chat-completions, base_url: '%s/v1'}
  lab-b: {kind: openai-chat-completions, base_url: '%s/v1'}
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
  gateway-b: {endpoint: lab-b, credential: 'env:LAB_B_KEY'}
context_limits:
  - {provider: openai-chat-completions, endpoint: 'lab-a %s/v1', account: gateway-a, model: shared-model, context_window: 4096, output_limit: 777}
  - {provider: openai-chat-completions, endpoint: 'lab-b %s/v1', account: gateway-b, model: shared-model, context_window: 16384, output_limit: 778}
`, low.URL, high.URL, low.URL, high.URL)
	if err := os.WriteFile(filepath.Join(c.home, ".config", "thras", "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	c.file(".thras/config.yaml", customConfig(high.URL))
	run := func(endpoint string) ([]byte, error) {
		cmd := customCommand(c, low.URL+","+high.URL, "run", "--endpoint", endpoint, "--model", "shared-model", strings.Repeat("a", 5000))
		cmd.Env = append(cmd.Env, "LAB_B_KEY=another-scripted-key")
		return cmd.CombinedOutput()
	}
	if out, err := run("lab-a"); err == nil || lowCalls.Load() != 0 || !strings.Contains(string(out), "CONTEXT_BUDGET_EXHAUSTED") {
		t.Fatalf("low endpoint: %v %s", err, out)
	}
	if out, err := run("lab-b"); err != nil || highCalls.Load() != 1 || !strings.Contains(string(out), "fit") {
		t.Fatalf("high endpoint: %v %s", err, out)
	}
}

func TestContextProviderRejectionWithoutRetry(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":"context_length_exceeded","message":"rejected"}}`)
	}))
	defer server.Close()
	out, err := c.cmd(server.URL, "run", "--output", "jsonl", "fit locally").Output()
	if err == nil || calls.Load() != 1 || !strings.Contains(string(out), "CONTEXT_BUDGET_EXHAUSTED") || !strings.Contains(string(out), "provider limits unknown") {
		t.Fatalf("expected explicit rejection without retry: calls=%d err=%v output=%s", calls.Load(), err, out)
	}
}

func TestContextBudgetPreflightAndLocalExplanation(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body := readRequest(t, r); !strings.Contains(body, `"max_output_tokens":777`) {
			t.Error("configured output limit was not sent")
		}
		calls.Add(1)
		answer(w, "fit", nil)
	}))
	defer server.Close()
	config := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	limits := func(window int) {
		if err := os.WriteFile(config, []byte(fmt.Sprintf("schema: thras.config/v1\ncontext_limits:\n  - provider: openai\n    endpoint: https://api.openai.com/v1\n    account: %x\n    model: budget-model\n    context_window: %d\n    output_limit: 777\n", sha256.Sum256([]byte("thras/openai/credential/v1\x00"+testKey)), window)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	limits(4096)
	out, err := c.cmd(server.URL, "run", "--output", "jsonl", "--model", "budget-model", strings.Repeat("a", 5000)).Output()
	if err == nil || calls.Load() != 0 || !strings.Contains(string(out), "CONTEXT_BUDGET_EXHAUSTED") {
		t.Fatalf("expected local refusal with no request: %v %s", err, out)
	}
	events := records(t, string(out))
	id, _ := events[len(events)-1]["session_id"].(string)
	if id == "" {
		t.Fatalf("missing session ID: %s", out)
	}
	_, journal := c.session(id)
	if !strings.Contains(journal, "context.exhausted") {
		t.Fatal("missing durable exhaustion receipt")
	}
	limits(32768)
	out, err = c.cmd("", "context", "--explain", id).CombinedOutput()
	if err != nil || calls.Load() != 0 || !strings.Contains(string(out), "trusted user configuration") || !strings.Contains(string(out), "largest_contributors") {
		t.Fatalf("local explanation: %v %s", err, out)
	}
	resume := c.cmd(server.URL, "resume", id)
	resume.Stdin = strings.NewReader("continue\n")
	out, err = resume.CombinedOutput()
	if err != nil || calls.Load() != 1 || !strings.Contains(string(out), "fit") {
		t.Fatalf("corrected budget on pinned route: %v %s", err, out)
	}
}
