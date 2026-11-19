package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const customKey = "custom-scripted-do-not-record"

// Use the real production transport against an explicitly configured loopback
// origin. Refuse every other destination, including the real OpenAI API.
func TestCustomCLIProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[1] != "-test.run=^TestCustomCLIProcess$" || os.Args[2] != "--" {
		return
	}
	os.Exit(entrypoint(os.Args[3:], os.Stdout, os.Stderr, customLoopbackTransport(os.Getenv("THRAS_TEST_SERVER"))))
}

type customLoopbackTransport string

func (s customLoopbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if s == "" || req.URL.Scheme+"://"+req.URL.Host != string(s) {
		return nil, fmt.Errorf("test refuses a non-scripted provider request")
	}
	return http.DefaultTransport.RoundTrip(req)
}

func customConfig(endpoint string) string {
	return fmt.Sprintf(`schema: thras.config/v1
providers:
  lab-a:
    kind: openai-chat-completions
    base_url: %s/custom/v1
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
`, endpoint)
}

func customCLI(t *testing.T, endpoint string) cliFixture {
	t.Helper()
	c := newCLI(t)
	path := filepath.Join(c.home, ".config", "thras")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "config.yaml"), []byte(customConfig(endpoint)), 0600); err != nil {
		t.Fatal(err)
	}
	return c
}

func customCommand(c cliFixture, endpoint string, args ...string) *exec.Cmd {
	cmd := c.cmd(endpoint, args...)
	cmd.Args[1] = "-test.run=^TestCustomCLIProcess$"
	cmd.Env = append(cmd.Env, "LAB_A_KEY="+customKey)
	return cmd
}

func TestCustomCatalogUsesFreshEndpointModels(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/custom/v1/models" || r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Error("catalog did not use only the configured endpoint's models API and credential")
		}
		fmt.Fprintf(w, `{"data":[{"id":"lab/model-%d"}]}`, requests.Add(1))
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	for i := 1; i <= 2; i++ {
		out, err := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a").CombinedOutput()
		if err != nil || string(out) != fmt.Sprintf("lab/model-%d\n", i) {
			t.Fatalf("catalog list %d: %v\n%s", i, err, out)
		}
	}
}

func customEvent(w http.ResponseWriter, event obj) {
	w.Header().Set("Content-Type", "text/event-stream")
	data, _ := json.Marshal(event)
	fmt.Fprintf(w, "data: %s\n\n", data)
	w.(http.Flusher).Flush()
}

func customChoice(w http.ResponseWriter, delta obj, finish any) {
	customEvent(w, obj{"choices": []obj{{"index": 0, "delta": delta, "finish_reason": finish}}})
}

func TestCustomSelectedModelRunsWithoutCatalog(t *testing.T) {
	var inference atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+customKey {
			t.Error("wrong custom credential")
		}
		switch {
		case r.Method == http.MethodGet && r.URL.RequestURI() == "/custom/v1/models":
			http.Error(w, customKey, http.StatusNotImplemented)
		case r.Method == http.MethodPost && r.URL.RequestURI() == "/custom/v1/chat/completions":
			inference.Add(1)
			var request struct {
				Model    string
				Stream   bool
				Messages []obj
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "vendor/coding-model" || !request.Stream ||
				len(request.Messages) != 2 || request.Messages[0]["role"] != "system" || request.Messages[1]["role"] != "user" ||
				request.Messages[1]["content"] != "reply to [REDACTED]" {
				t.Error("wrong destination request or prompt redaction")
			}
			customChoice(w, obj{"role": "assistant", "content": "hello custom-scripted-"}, nil)
			customChoice(w, obj{"content": "do-not-record"}, nil)
			customChoice(w, obj{}, "stop")
			customEvent(w, obj{"choices": []obj{}, "usage": obj{"prompt_tokens": 7, "completion_tokens": 2, "total_tokens": 9,
				"prompt_tokens_details": obj{"cached_tokens": 0}}})
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			t.Error("unexpected custom endpoint request")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := customCLI(t, server.URL)
	listing, err := customCommand(c, server.URL, "models", "list", "--endpoint", "lab-a").CombinedOutput()
	if err == nil || !strings.Contains(string(listing), "does not support model listing") || strings.Contains(string(listing), customKey) || inference.Load() != 0 {
		t.Fatalf("listing should fail explicitly without inference or secret disclosure: %v\n%s", err, listing)
	}
	var stderr strings.Builder
	cmd := customCommand(c, server.URL, "run", "--model", "custom-a", "--output", "jsonl", "reply to "+customKey)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || inference.Load() != 1 || strings.Contains(string(out)+stderr.String(), customKey) {
		t.Fatalf("expected one successful custom inference and no disclosure: %v\n%s\n%s", err, stderr.String(), out)
	}
	events := records(t, string(out))
	finished := events[len(events)-1]["data"].(obj)
	if finished["status"] != "completed" || finished["text"] != "hello [REDACTED]" || !strings.Contains(stderr.String(), server.URL+"/custom/v1") ||
		!strings.Contains(stderr.String(), "vendor/coding-model") {
		t.Fatalf("stream reply or concrete route not shown: %s\n%s", stderr.String(), out)
	}
	var usage obj
	for _, event := range events {
		if event["type"] == "model.response" {
			usage, _ = event["data"].(obj)["usage"].(obj)
		}
	}
	if usage["input_tokens"] != float64(7) || usage["cached_tokens"] != float64(0) || usage["reasoning_tokens"] != nil {
		t.Fatalf("unexpected usage: %v", usage)
	}
	trace, raw := c.session(events[0]["session_id"].(string))
	pinned := trace[0]["data"].(obj)
	if pinned["provider"] != "openai-chat-completions" || pinned["account"] != "gateway-a" || pinned["model"] != "vendor/coding-model" ||
		!strings.Contains(fmt.Sprint(pinned["endpoint"]), server.URL+"/custom/v1") || strings.Contains(raw, customKey) {
		t.Fatalf("session did not pin the actual custom route or exposed credential material: %v", pinned)
	}
}
