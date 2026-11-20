package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRunJSONLSeparatesSetupAndLogFailuresFromTaskEvents(t *testing.T) {
	c := newCLI(t)
	cmd := c.cmd("", "run", "--output", "jsonl", "Summarize")
	cmd.Env = append(cmd.Env, "OPENAI_API_KEY=")
	setup := records(t, string(expectExit(t, cmd, 1)))
	if len(setup) != 1 || setup[0]["type"] != "cli.error" || setup[0]["phase"] != "setup" ||
		setup[0]["status"] != "failed" || setup[0]["id"] != nil || !strings.Contains(setup[0]["error"].(string), "set OPENAI_API_KEY") {
		t.Fatalf("unexpected setup failure: %v", setup)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, strings.Repeat("a", 3000), nil)
	}))
	defer server.Close()
	cmd = c.cmd(server.URL, "run", "--output", "jsonl", "Summarize")
	cmd.Env = append(cmd.Env, "THRAS_TEST_LIMIT_LOG=yes")
	persistence := records(t, string(expectExit(t, cmd, 1)))
	if len(persistence) < 2 {
		t.Fatalf("missing trace and persistence diagnostic: %v", persistence)
	}
	for _, e := range persistence {
		if e["type"] == "task.finished" {
			t.Fatalf("emitted a task finish that could not be recorded: %v", e)
		}
	}
	last := persistence[len(persistence)-1]
	if last["type"] != "cli.error" || last["phase"] != "persistence" || last["status"] != "failed" ||
		last["session_id"] != persistence[0]["session_id"] || last["id"] != nil || !strings.Contains(last["error"].(string), "could not append session event") {
		t.Fatalf("unexpected log failure: %v", last)
	}
}

func TestChatAndResumeEOFReportSessionWithoutATurn(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer(w, "Should not be requested.", nil)
	}))
	defer server.Close()
	for _, format := range []string{"json", "jsonl"} {
		t.Run(format, func(t *testing.T) {
			c := newCLI(t)
			id := idleSession(t, format, expectExit(t, c.cmd(server.URL, "chat", "--output", format), 0))
			history, raw := c.session(id)
			if len(history) != 1 || history[0]["type"] != "session.started" {
				t.Fatalf("empty chat invented a turn: %s", raw)
			}
			if got := idleSession(t, format, expectExit(t, c.cmd(server.URL, "resume", "--output", format, id), 0)); got != id {
				t.Fatalf("wrong resumed ID: %q != %q", got, id)
			}
			if _, got := c.session(id); got != raw || requests.Load() != 0 {
				t.Fatal("idle chat or resume made a provider request or appended a turn")
			}
		})
	}
}

func idleSession(t *testing.T, format string, stdout []byte) string {
	t.Helper()
	var output []obj
	if format == "json" {
		if err := json.Unmarshal(stdout, &output); err != nil {
			t.Fatalf("invalid JSON: %s (%v)", stdout, err)
		}
	} else {
		output = records(t, string(stdout))
	}
	if len(output) != 1 || output[0]["type"] != "session.idle" || output[0]["status"] != "idle" || output[0]["task_id"] != nil {
		t.Fatalf("expected one session-only idle status: %s", stdout)
	}
	id, _ := output[0]["session_id"].(string)
	if len(id) != 32 {
		t.Fatalf("invalid session ID: %q", id)
	}
	return id
}

func TestRunClassifiesHTTPStatusWithoutAUsableErrorBody(t *testing.T) {
	for _, tc := range []struct {
		status           int
		body, diagnostic string
	}{
		{401, "upstream HTML: " + testKey, "denied authorization"},
		{429, `{"error":` + testKey, "rate limit or quota"},
		{502, "upstream HTML: " + testKey, "try again later"},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			c := newCLI(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				readRequest(t, r)
				if tc.status == 429 {
					// A truncated JSON error body also makes the SDK return a
					// body read error rather than a typed OpenAI error.
					w.Header().Set("Content-Length", "1000")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			cmd := c.cmd(server.URL, "run", "--output", "jsonl", "Summarize")
			var stderr strings.Builder
			cmd.Stderr = &stderr
			stdout := expectExit(t, cmd, 1)
			events := records(t, string(stdout))
			_, raw := c.session(events[len(events)-1]["session_id"].(string))
			if !strings.Contains(string(stdout), tc.diagnostic) || strings.Contains(raw+string(stdout)+stderr.String(), testKey) || strings.Contains(raw+string(stdout)+stderr.String(), "upstream HTML") {
				t.Fatalf("missing safe status diagnostic: %s", stdout)
			}
		})
	}
}

func TestRunTextDoesNotSendModelTerminalControls(t *testing.T) {
	c := newCLI(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		sse(w, "response.output_text.delta", obj{"delta": "Café\n\r\x1b"})
		answer(w, "[2J\u009bH\a\u202eDone.\n", nil)
	}))
	defer server.Close()
	stdout := string(expectExit(t, c.cmd(server.URL, "run", "Summarize"), 0))
	if !strings.Contains(stdout, "Café\n") || !strings.Contains(stdout, "Done.\n") || strings.ContainsAny(stdout, "\r\x1b\u009b\a\u202e") {
		t.Fatalf("unsafe or missing terminal text: %q", stdout)
	}
}

func TestRunRejectsCredentialInDecodedToolArguments(t *testing.T) {
	for _, tc := range []struct{ name, args string }{
		{"nested value", `{"path":[{"nested":"\u0073k-scripted-do-not-record"}]}`},
		{"duplicate field name", `{"\u0073k-scripted-do-not-record":"ignored","\u0073k-scripted-do-not-record":"last"}`},
		{"duplicate field value", `{"path":"\u0073k-scripted-do-not-record","path":"hello.txt"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				readRequest(t, r)
				if requests.Add(1) == 1 {
					complete(w, []obj{toolCall("unsafe", "read_file", tc.args)}, nil)
					return
				}
				answer(w, "Should not be requested.", nil)
			}))
			defer server.Close()
			stdout := expectExit(t, c.cmd(server.URL, "run", "--output", "jsonl", "Read a file"), 1)
			events := records(t, string(stdout))
			_, raw := c.session(events[len(events)-1]["session_id"].(string))
			if requests.Load() != 1 || strings.Contains(raw+string(stdout), `"arguments"`) || !strings.Contains(string(stdout), "credential in a tool call") {
				t.Fatalf("unsafe call was not rejected before recording/forwarding: %s", stdout)
			}
		})
	}
}

func TestResumeRejectsReplacedCredentialBeforeRequestOrAppend(t *testing.T) {
	c := newCLI(t)
	id := completedRun(t, c)
	_, raw := c.session(id)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer(w, "Should not be requested.", nil)
	}))
	defer server.Close()
	const replacement = "sk-different-scripted-credential"
	cmd := c.cmd(server.URL, "resume", id)
	cmd.Env = append(cmd.Env, "OPENAI_API_KEY="+replacement)
	cmd.Stdin = strings.NewReader("Fresh instruction\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	_, got := c.session(id)
	if cmd.ProcessState.ExitCode() != 1 || !strings.Contains(stderr.String(), "start a new session") || requests.Load() != 0 || got != raw {
		t.Fatalf("credential change was not refused before request or append: %v; requests=%d; changed=%t; %s", err, requests.Load(), got != raw, stderr.String())
	}
	for _, key := range []string{testKey, replacement} {
		if strings.Contains(got+string(stdout)+stderr.String(), key) {
			t.Fatal("credential was exposed")
		}
	}
}
