package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHandoffSaveAndShowWithoutInference(t *testing.T) {
	c := newCLI(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "A model reply is not a work-unit decision", nil)
	}))
	defer srv.Close()
	out, err := c.cmd(srv.URL, "run", "--output", "jsonl", "Prompt from source").Output()
	if err != nil {
		t.Fatal(err)
	}
	events := records(t, string(out))
	sourceID := events[0]["session_id"].(string)
	_, original := c.session(sourceID)
	out, err = c.cmd("", "handoff", "save", "--decisions", "Keep the interface", "--next", "Add regression coverage", sourceID).CombinedOutput()
	if err != nil {
		t.Fatalf("save: %v: %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	_, saved := c.session(sourceID)
	if !strings.HasPrefix(saved, original) || !strings.HasPrefix(id, sourceID+":") {
		t.Fatal("handoff was not appended to the source journal")
	}
	out, err = c.cmd("", "handoff", "show", id).CombinedOutput()
	if err != nil {
		t.Fatalf("show: %v: %s", err, out)
	}
	var record obj
	if err := json.Unmarshal(out, &record); err != nil {
		t.Fatal(err)
	}
	if record["id"] != id || record["decisions"] != "Keep the interface" || record["next_work"] != "Add regression coverage" || record["verification"] != "no recorded check" {
		t.Fatalf("unexpected handoff: %s", out)
	}
	if strings.Contains(string(out), "A model reply") || strings.Contains(string(out), "Prompt from source") {
		t.Fatal("handoff included the conversation")
	}
	if _, after := c.session(sourceID); after != saved {
		t.Fatal("show modified the source journal")
	}
}

func TestHandoffImportsHistoricalCheckOnPinnedRouteWithoutApproval(t *testing.T) {
	const sourcePrompt = "private source conversation"
	const sourceReply = "finished source conversation"
	const nextPrompt = "start next work unit"
	const nextWork = "Add another case to the regression suite"
	const decisions = "Retain the old interface"
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := readCodingChat(t, r)
		switch requests.Add(1) {
		case 1:
			chatCalls(w, chatCall(0, "approved-source-check", "run_project_check", `{}`))
			customChoice(w, obj{}, "tool_calls")
		case 2:
			customChoice(w, obj{"content": sourceReply}, "stop")
		case 3:
			if len(req.Messages) != 3 || req.Messages[1]["role"] != "assistant" || req.Messages[2]["content"] != nextPrompt {
				t.Errorf("expected only instructions, the historical handoff and the fresh instruction: %#v", req.Messages)
			} else {
				history, _ := req.Messages[1]["content"].(string)
				for _, want := range []string{decisions, nextWork, "historical verification only", `"status":"passed"`} {
					if !strings.Contains(history, want) {
						t.Errorf("missing %q in imported handoff: %s", want, history)
					}
				}
				for _, forbidden := range []string{sourcePrompt, sourceReply, "approved-source-check", "check stdout"} {
					if strings.Contains(history, forbidden) {
						t.Errorf("import leaked %q", forbidden)
					}
				}
			}
			chatCalls(w, chatCall(0, "needs-new-approval", "run_project_check", `{}`))
			customChoice(w, obj{}, "tool_calls")
		default:
			t.Error("unexpected inference")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		chatDone(w)
	}))
	defer srv.Close()
	c := customCLI(t, srv.URL)
	config := customConfig(srv.URL)
	setPoolConfig(c, strings.Replace(config, "providers:", "model: {default_route: custom-a}\nproviders:", 1))
	argv := projectCheckArgv("pass", "only ran in source session")
	cmd := configuredCheck(customCommand(c, srv.URL, "run", "--output", "jsonl", sourcePrompt), argv...)
	terminal, review, wait := startTTYRun(t, cmd)
	if shown := review(); !strings.Contains(shown, "Run project check") {
		t.Fatalf("expected check review, got %q", shown)
	}
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	sourceEvents := wait(0)
	sourceID := sourceEvents[len(sourceEvents)-1]["session_id"].(string)
	history, _ := c.session(sourceID)
	var checkID string
	for _, e := range history {
		if e["type"] == "tool.started" {
			checkID, _ = e["id"].(string)
		}
	}
	if checkID == "" {
		t.Fatal("check start not recorded")
	}
	foreign := strings.Repeat("0", 32) + ":1"
	bad := c.cmd("", "handoff", "save", "--decisions", decisions, "--next", nextWork, "--check", foreign, sourceID)
	if out, err := bad.CombinedOutput(); err == nil || !strings.Contains(string(out), "source session") {
		t.Fatalf("accepted foreign evidence: %v: %s", err, out)
	}
	id := strings.TrimSpace(string(expectExit(t, c.cmd("", "handoff", "save", "--decisions", decisions, "--next", nextWork, "--check", checkID, sourceID), 0)))
	_, saved := c.session(sourceID)
	before := expectExit(t, c.cmd("", "handoff", "show", id), 0)
	if !strings.Contains(string(before), checkID) || !strings.Contains(string(before), `"status": "passed"`) {
		t.Fatalf("expected source receipt: %s", before)
	}
	c.file("check.marker", "manually changed since source check")
	if after := expectExit(t, c.cmd("", "handoff", "show", id), 0); string(before) != string(after) {
		t.Fatalf("workspace change altered historical evidence: %s", after)
	}

	// Change the trusted default to another model on the same endpoint.
	setPoolConfig(c, strings.Replace(config, "providers:", "model: {default_route: other}\nproviders:", 1)+"  other: {account: gateway-a, model: vendor/different}\n")
	for _, args := range [][]string{{"--model", "vendor/different"}, {"--provider", "openai"}, {"--endpoint", "wrong"}} {
		out, err := customCommand(c, srv.URL, append(append([]string{"run", "--handoff", id}, args...), nextPrompt)...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "model route differs") {
			t.Fatalf("accepted incompatible route %v: %v: %s", args, err, out)
		}
	}
	wrong := customCommand(c, srv.URL, "run", "--handoff", id, nextPrompt)
	wrong.Dir = t.TempDir()
	if out, err := wrong.CombinedOutput(); err == nil || !strings.Contains(string(out), "workspace differs") {
		t.Fatalf("accepted different workspace: %v: %s", err, out)
	}
	if requests.Load() != 2 {
		t.Fatalf("incompatible handoff triggered inference: %d", requests.Load())
	}

	cmd = configuredCheck(customCommand(c, srv.URL, "run", "--handoff", id, "--non-interactive", "--output", "jsonl", nextPrompt), argv...)
	out, err := cmd.Output()
	if err == nil {
		t.Fatalf("approved source check incorrectly authorized fresh check: %s", out)
	}
	events := records(t, string(out))
	if len(events) == 0 {
		t.Fatalf("missing new session: %v", err)
	}
	freshID := fmt.Sprint(events[0]["session_id"])
	if freshID == sourceID || requests.Load() != 3 {
		t.Fatalf("handoff did not start a separate session on the pinned route: %s", out)
	}
	_, journal := c.session(freshID)
	for _, want := range []string{"handoff.imported", "approval.requested", `"decision":"unavailable"`} {
		if !strings.Contains(journal, want) {
			t.Errorf("missing %q in new session journal: %s", want, journal)
		}
	}
	for _, forbidden := range []string{sourcePrompt, sourceReply, `"decision":"approved"`, `"type":"tool.started"`} {
		if strings.Contains(journal, forbidden) {
			t.Errorf("new session journal contains %q: %s", forbidden, journal)
		}
	}
	c.content("check.marker", "manually changed since source check")
	if _, after := c.session(sourceID); saved != after {
		t.Fatal("import modified the source journal")
	}
	if _, err := os.Stat(filepath.Join(c.home, "unscripted-request")); !os.IsNotExist(err) {
		t.Fatalf("unexpected external request: %v", err)
	}
}

func TestHandoffDistinguishesUnknownCheckFromNoRecordedCheck(t *testing.T) {
	c := newCLI(t)
	argv := projectCheckArgv("pass", "process effect is not a receipt")
	srv := toolServer(t, "run_project_check", []obj{requestCheck("interrupted")}, func(obj) {})
	cmd := configuredCheck(c.cmd(srv.URL, "run", "--output", "jsonl", "Try to verify"), argv...)
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	sourceID := events[len(events)-1]["session_id"].(string)
	history, raw := c.session(sourceID)
	lines := strings.SplitAfter(raw, "\n")
	var checkID string
	for i, e := range history {
		if e["type"] == "tool.started" {
			checkID = e["id"].(string)
			// Reproduce the durable prefix of an interruption, like the resume tests.
			if err := os.WriteFile(c.logPath(sourceID), []byte(strings.Join(lines[:i+1], "")), 0600); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if checkID == "" {
		t.Fatal("missing check start")
	}
	save := func() []string {
		return []string{"handoff", "save", "--decisions", "Do not assume a pass", "--next", "Run the check again", "--check", checkID, sourceID}
	}
	if out, err := c.cmd("", save()...).CombinedOutput(); err == nil || !strings.Contains(string(out), "latest turn to have completed") {
		t.Fatalf("accepted a handoff before a completed turn: %v: %s", err, out)
	}
	followup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "No result was recorded", nil)
	}))
	defer followup.Close()
	resume := configuredCheck(c.cmd(followup.URL, "resume", "--output", "jsonl", sourceID), argv...)
	resume.Stdin = strings.NewReader("Record the uncertainty\n")
	finishedSession(t, expectExit(t, resume, 0), "No result was recorded")
	id := strings.TrimSpace(string(expectExit(t, c.cmd("", save()...), 0)))
	out := expectExit(t, c.cmd("", "handoff", "show", id), 0)
	var h struct {
		Verification string
		Checks       []obj
	}
	if err := json.Unmarshal(out, &h); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.Verification, "historical verification only") || len(h.Checks) != 1 || h.Checks[0]["status"] != "unknown" || h.Checks[0]["run_id"] != checkID || h.Checks[0]["result_id"] != nil {
		t.Fatalf("unknown outcome was lost or misreported: %s", out)
	}
}
