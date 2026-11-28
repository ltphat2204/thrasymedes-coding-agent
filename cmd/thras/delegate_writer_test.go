package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"thrasymedes/internal/infrastructure/session"
)

func delegateWriterCall(assignment string, paths ...string) obj {
	args, _ := json.Marshal(obj{"writer": obj{"assignment": assignment, "paths": paths}})
	return toolCall("dispatch-writer", "delegate", string(args))
}

func delegateWriterResult(t *testing.T, body, id string) obj {
	t.Helper()
	result, ok := toolResults(t, body)[id].(obj)
	if !ok {
		t.Errorf("missing tool result for %s", id)
	}
	return result
}

func TestDelegatedWriterScopeApprovalAndAttribution(t *testing.T) {
	for _, tc := range []struct {
		name, reply, decision, outcome string
		autoWrite                      bool
	}{
		{"approved", "yes\n", "approved", "completed", false},
		{"denied", "no\n", "denied", "completed", false},
		{"unavailable", "", "unavailable", "approval_required", false},
		{"auto-write-approved", "yes\n", "approved", "completed", true},
		{"auto-write-denied", "no\n", "denied", "completed", true},
		{"auto-write-unavailable", "", "unavailable", "approval_required", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			const sensitive = ".github/workflows/deploy.yml"
			c.file("work.txt", "original\n")
			c.file("outside.txt", "outside\n")
			c.file(sensitive, "sensitive\n")
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				if strings.Contains(body, "parent task marker") {
					if requests.Add(1) == 1 {
						complete(w, []obj{delegateWriterCall("child assignment marker", "work.txt", sensitive)}, nil)
						return
					}
					result := delegateWriterResult(t, body, "dispatch-writer")
					var children []struct{ Status, Evidence string }
					content, _ := result["content"].(string)
					if err := json.Unmarshal([]byte(content), &children); err != nil || len(children) != 1 || children[0].Status != tc.outcome || children[0].Evidence == "" {
						t.Errorf("unexpected delegation receipt: %v (%v)", result, err)
					}
					answer(w, "parent finished", nil)
					return
				}
				switch requests.Add(1) {
				case 2:
					if !strings.Contains(body, "child assignment marker") || !strings.Contains(body, `"name":"edit_file"`) || strings.Contains(body, `"name":"delegate"`) {
						t.Errorf("unexpected writer request: %s", body)
					}
					complete(w, []obj{
						editCall("outside", "outside.txt", "must not be shown"),
						editCall("sensitive", sensitive, "must not be shown"),
						toolCall("recursive", "delegate", `{"explorers":[{"assignment":"unexpected grandchild"}]}`),
						editCall("allowed", "work.txt", "replacement\n"),
					}, nil)
				case 3:
					if tc.reply == "" {
						t.Error("blocked writer continued to the provider")
					}
					for id, reason := range map[string]string{"outside": "outside delegated write scope", "sensitive": "sensitive edit denied", "recursive": "tool denied by delegated scope"} {
						result := delegateWriterResult(t, body, id)
						message, _ := result["error"].(string)
						if !strings.Contains(message, reason) {
							t.Errorf("%s was not refused by the expected boundary: %v", id, result)
						}
					}
					result := delegateWriterResult(t, body, "allowed")
					if tc.decision == "approved" && (result["error"] != nil || result["content"] == nil) || tc.decision == "denied" && result["error"] != "action denied" {
						t.Errorf("wrong approved/denied edit result: %v", result)
					}
					answer(w, "writer finished", nil)
				default:
					t.Error("unexpected writer request")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()

			args := []string{"run", "--delegate", "--output", "jsonl"}
			if tc.autoWrite {
				args = append(args, "--auto-write")
			}
			var parent, prompt string
			if tc.reply == "" {
				parent = finishedSession(t, expectExit(t, c.cmd(server.URL, append(args, "--non-interactive", "parent task marker")...), 0), "parent finished")
			} else {
				terminal, review, wait := startTTYCommand(t, c.cmd(server.URL, append(args, "parent task marker")...))
				prompt = review()
				for _, want := range []string{`"work.txt"`, `"original\n"`, `"replacement\n"`} {
					if !strings.Contains(prompt, want) || strings.Contains(prompt, "must not be shown") {
						t.Fatalf("wrong terminal approval: %q", prompt)
					}
				}
				c.content("work.txt", "original\n")
				if _, err := terminal.WriteString(tc.reply); err != nil {
					t.Fatal(err)
				}
				parent = finishedSession(t, []byte(wait(0)), "parent finished")
			}

			out := expectExit(t, c.cmd("", "delegate", "status", parent), 0)
			var report struct {
				Children []struct {
					SessionID        string `json:"session_id"`
					Status, Evidence string
					Scope            struct {
						Parent string `json:"parent_session_id"`
						Mode   string
						Paths  []string
					}
				}
			}
			if err := json.Unmarshal(out, &report); err != nil || len(report.Children) != 1 {
				t.Fatalf("expected exactly one writer: %s (%v)", out, err)
			}
			child := report.Children[0]
			if child.SessionID == "" || child.SessionID == parent || child.Evidence == "" || child.Status != tc.outcome || child.Scope.Parent != parent || child.Scope.Mode != "writer" || !slices.Equal(child.Scope.Paths, []string{"work.txt", sensitive}) {
				t.Fatalf("wrong writer scope: %s", out)
			}
			if prompt != "" && !strings.Contains(prompt, child.SessionID) {
				t.Fatalf("approval did not identify the writer: %q", prompt)
			}
			journal, raw := c.session(child.SessionID)
			var approvals []string
			var started int
			for _, e := range journal {
				switch e["type"] {
				case "approval.requested":
					approvals = append(approvals, "requested")
				case "approval.decided":
					approvals = append(approvals, e["data"].(obj)["decision"].(string))
				case "tool.started":
					started++
				}
			}
			if !slices.Equal(approvals, []string{"requested", tc.decision}) {
				t.Fatalf("wrong child approvals: %s", raw)
			}
			c.content("outside.txt", "outside\n")
			c.content(sensitive, "sensitive\n")
			parentDiff := expectExit(t, c.cmd("", "diff", "--session", parent), 0)
			childDiff := expectExit(t, c.cmd("", "diff", "--session", child.SessionID), 0)
			if len(parentDiff) != 0 || len(checkpointList(t, c, parent)) != 0 {
				t.Fatalf("parent claimed child edits: %s", parentDiff)
			}
			checkpoints := checkpointList(t, c, child.SessionID)
			if tc.decision == "approved" {
				c.content("work.txt", "replacement\n")
				if started != 1 || len(checkpoints) != 1 || checkpoints[0]["path"] != "work.txt" || checkpoints[0]["status"] != "completed" || !strings.Contains(string(childDiff), "-original\n+replacement\n") {
					t.Fatalf("wrong child edit evidence: %v %s\n%s", checkpoints, childDiff, raw)
				}
			} else {
				c.content("work.txt", "original\n")
				if started != 0 || len(checkpoints) != 0 || len(childDiff) != 0 {
					t.Fatalf("unapproved write attributed: %v %s\n%s", checkpoints, childDiff, raw)
				}
			}
		})
	}
}

func TestDelegatedWriterCodeModeBoundaries(t *testing.T) {
	t.Run("native", func(t *testing.T) { testDelegatedWriterCodeMode(t, false) })
	t.Run("forced_fallback", func(t *testing.T) { testDelegatedWriterCodeMode(t, true) })
}

func testDelegatedWriterCodeMode(t *testing.T, fallback bool) {
	c := newCLI(t)
	c.file("work.txt", "original")
	c.file("outside.txt", "outside")
	const sensitive = ".github/workflows/deploy.yml"
	c.file(sensitive, "sensitive")
	const source = `const scoped = tools.edit({path:"outside.txt", content:"changed"});
const sensitive = tools.edit({path:".github/workflows/deploy.yml", content:"changed"});
const excluded = tools.invoke("run_project_check", {});
const before = tools.read({path:"work.txt"});
const allowed = tools.edit({path:"work.txt", content:"approved nested change"});
return [scoped.error, sensitive.error, excluded.error, before.content, allowed.content].join("|");`
	var rounds atomic.Int32
	var verified atomic.Bool
	probe := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			verified.Store(offeredCode(t, body))
			probe <- verified.Load()
			complete(w, []obj{delegateWriterCall("exercise nested tool scope", "work.txt", sensitive)}, nil)
		case 2:
			if offeredCode(t, body) != verified.Load() {
				t.Error("writer did not inherit the parent's verified Code Mode availability")
			}
			complete(w, []obj{scriptCall("nested", obj{"source": source})}, nil)
		case 3:
			result := delegateWriterResult(t, body, "nested")
			if verified.Load() {
				content, _ := result["content"].(string)
				for _, want := range []string{"outside delegated write scope", "sensitive edit denied", "tool denied by delegated scope", "|original|approved edit applied"} {
					if !strings.Contains(content, want) || result["code"] == nil || result["error"] != nil {
						t.Errorf("nested boundary did not return %q: %v", want, result)
					}
				}
			} else if result["error"] == nil || result["code"] != nil {
				t.Errorf("writer used Code Mode without verified isolation: %v", result)
			}
			answer(w, "writer finished", nil)
		case 4:
			answer(w, "parent finished", nil)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	cmd := c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "exercise Code Mode")
	if fallback {
		cmd.Env = append(cmd.Env, "TMPDIR="+filepath.Join(c.home, "missing-probe-directory"))
	}
	terminal, review, wait := startTTYCommand(t, cmd)
	select {
	case available := <-probe:
		t.Logf("verified Code Mode available: %t", available)
		if available && fallback {
			t.Error("Code Mode was advertised despite the failed isolation probe")
		}
		if available {
			if prompt := review(); !strings.Contains(prompt, `"work.txt"`) || !strings.Contains(prompt, `"approved nested change"`) || !strings.Contains(prompt, "Delegated edit by") {
				t.Fatalf("wrong nested approval: %q", prompt)
			}
			c.content("work.txt", "original")
			if _, err := terminal.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no provider request for the Code Mode probe")
	}
	finishedSession(t, []byte(wait(0)), "parent finished")
	if rounds.Load() != 4 {
		t.Fatalf("expected four requests, got %d", rounds.Load())
	}
	if verified.Load() {
		c.content("work.txt", "approved nested change")
	} else {
		c.content("work.txt", "original")
	}
	c.content("outside.txt", "outside")
	c.content(sensitive, "sensitive")
}

func TestDelegatedReviewerUsesOnlyPinnedWriterEvidence(t *testing.T) {
	c := newCLI(t)
	c.file("work.txt", "original\n")
	c.file("ticket.md", "spec input marker\n")
	c.file("standards.md", "standards input marker\n")
	const writerPrompt = "private writer assignment marker"
	const writerAnswer = "private writer answer marker"
	const finished = "parent finished"
	reviewCall := func(id, source string) obj {
		args, _ := json.Marshal(obj{"reviewer": obj{
			"source_session": source, "spec": "ticket.md", "standards": []string{"standards.md"},
			"acceptance": []string{"acceptance input marker"},
		}})
		return toolCall(id, "delegate", string(args))
	}
	type receipt struct {
		Session      string `json:"session_id"`
		Status, Text string
	}
	decodeReceipt := func(body, id string) receipt {
		result := delegateWriterResult(t, body, id)
		content, _ := result["content"].(string)
		var receipts []receipt
		if err := json.Unmarshal([]byte(content), &receipts); err != nil || len(receipts) != 1 || receipts[0].Session == "" || receipts[0].Status != "completed" {
			t.Errorf("bad %s receipt: %v (%v)", id, result, err)
			return receipt{}
		}
		return receipts[0]
	}
	var rounds atomic.Int32
	var writerID, reviewerID, foreignID atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if strings.Contains(body, "foreign session marker") {
			answer(w, "foreign session completed", nil)
			return
		}
		switch rounds.Add(1) {
		case 1:
			complete(w, []obj{delegateWriterCall(writerPrompt, "work.txt")}, nil)
		case 2:
			complete(w, []obj{editCall("writer-edit-call", "work.txt", "reviewed\n")}, nil)
		case 3:
			answer(w, writerAnswer, nil)
		case 4:
			writer := decodeReceipt(body, "dispatch-writer")
			writerID.Store(writer.Session)
			foreign, _ := foreignID.Load().(string)
			complete(w, []obj{reviewCall("unrelated-review", foreign), reviewCall("writer-review", writer.Session)}, nil)
		case 5:
			for _, want := range []string{"-original", "+reviewed", "spec input marker", "standards input marker", "acceptance input marker", "historical"} {
				if !strings.Contains(body, want) {
					t.Errorf("review input missing %q: %s", want, body)
				}
			}
			for _, forbidden := range []string{writerPrompt, writerAnswer, "writer-edit-call", "parent private marker", `"name":"edit_file"`, `"name":"read_file"`, `"name":"delegate"`} {
				if strings.Contains(body, forbidden) {
					t.Errorf("review received excluded context %q", forbidden)
				}
			}
			complete(w, []obj{editCall("review-edit", "work.txt", "not allowed\n")}, nil)
		case 6:
			if result := delegateWriterResult(t, body, "review-edit"); result["error"] == nil {
				t.Errorf("reviewer was allowed to edit: %v", result)
			}
			answer(w, `{"spec_compliance":"Meets the spec.","code_quality":"Keeps the change small."}`, nil)
		case 7:
			if result := delegateWriterResult(t, body, "unrelated-review"); result["error"] == nil {
				t.Errorf("unrelated review source was accepted: %v", result)
			}
			reviewerID.Store(decodeReceipt(body, "writer-review"))
			answer(w, finished, nil)
		default:
			t.Error("unexpected reviewer request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	foreign := expectExit(t, c.cmd(server.URL, "run", "--non-interactive", "--output", "jsonl", "foreign session marker"), 0)
	foreignID.Store(finishedSession(t, foreign, "foreign session completed"))
	terminal, review, wait := startTTYCommand(t, c.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "parent private marker"))
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	parent := finishedSession(t, []byte(wait(0)), finished)
	writer, _ := writerID.Load().(string)
	reviewer, _ := reviewerID.Load().(receipt)
	if writer == "" || reviewer.Session == "" || reviewer.Session == writer || reviewer.Session == parent || rounds.Load() != 7 {
		t.Fatalf("expected a fresh reviewer, got %v for writer %q after %d requests", reviewer, writer, rounds.Load())
	}
	out := expectExit(t, c.cmd("", "review", "show", reviewer.Session), 0)
	var report session.ReviewReport
	if err := json.Unmarshal(out, &report); err != nil || !report.Advisory || report.Inputs.SourceSession != writer || report.Fingerprint == "" || !strings.Contains(reviewer.Text, report.Fingerprint) || report.Findings.SpecCompliance != "Meets the spec." || report.Findings.CodeQuality != "Keeps the change small." {
		t.Fatalf("wrong review report: %s (%v)", out, err)
	}
	c.content("work.txt", "reviewed\n")
}

func TestDelegatedWriterLeaseSerializesIndependentCLI(t *testing.T) {
	holder, waiter, other := newCLI(t), newCLI(t), newCLI(t)
	waiter.workspace, other.workspace = holder.workspace, holder.workspace
	holder.file("writer.txt", "original writer\n")
	holder.file("other.txt", "original independent\n")
	betweenEdits, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	letWriterFinish := func() { once.Do(func() { close(release) }) }
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			complete(w, []obj{delegateWriterCall("lease holder", "writer.txt")}, nil)
		case 2:
			complete(w, []obj{editCall("first", "writer.txt", "first writer\n")}, nil)
		case 3:
			if result := delegateWriterResult(t, body, "first"); result["error"] != nil {
				t.Errorf("first writer edit failed: %v", result)
			}
			close(betweenEdits)
			select {
			case <-release:
				complete(w, []obj{editCall("second", "writer.txt", "second writer\n")}, nil)
			case <-r.Context().Done():
			}
		case 4:
			if result := delegateWriterResult(t, body, "second"); result["error"] != nil {
				t.Errorf("second writer edit failed: %v", result)
			}
			answer(w, "writer complete", nil)
		case 5:
			answer(w, "holder complete", nil)
		default:
			t.Error("unexpected lease holder request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	defer letWriterFinish()
	terminal, review, wait := startTTYCommand(t, holder.cmd(server.URL, "run", "--delegate", "--output", "jsonl", "hold writer lease"))
	approve := func(tty *os.File) {
		t.Helper()
		if _, err := tty.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
	}
	review()
	approve(terminal)
	select {
	case <-betweenEdits:
	case <-time.After(5 * time.Second):
		t.Fatal("holder did not reach the barrier between edits")
	}
	holder.content("writer.txt", "first writer\n")

	var waitingRequests atomic.Int32
	waitingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		if waitingRequests.Add(1) != 1 {
			t.Error("cancelled waiter reached the provider while the writer held the lease")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		complete(w, []obj{delegateWriterCall("cancelled waiter", "other.txt")}, nil)
	}))
	defer waitingServer.Close()
	waitingCmd := waiter.cmd(waitingServer.URL, "run", "--delegate", "--non-interactive", "--output", "jsonl", "wait for the lease")
	_, _, waitForExit := startTTYCommand(t, waitingCmd)
	waitForDelegateJournal(t, waiter, `"type":"delegation.admitted"`)
	if err := waitingCmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	stopped := records(t, waitForExit(130))
	stoppedID := stopped[len(stopped)-1]["session_id"].(string)
	status := expectExit(t, waiter.cmd("", "delegate", "status", stoppedID), 0)
	var report struct {
		Children []struct {
			Status   string
			Requests []obj
		}
	}
	if err := json.Unmarshal(status, &report); err != nil || len(report.Children) != 1 || report.Children[0].Status != "stopped" || len(report.Children[0].Requests) != 0 {
		t.Fatalf("expected an admitted, stopped child with no model requests: %s (%v)", status, err)
	}

	otherServer := editServer(t, []obj{editCall("independent-edit", "other.txt", "independent write\n")}, func(results obj) {
		if result, _ := results["independent-edit"].(obj); result["error"] != nil || result["content"] == nil {
			t.Errorf("independent edit failed after writer release: %v", result)
		}
	})
	otherTTY, otherReview, otherWait := startTTYRun(t, other.cmd(otherServer.URL, "run", "--output", "jsonl", "approve an independent edit"))
	otherReview()
	approve(otherTTY)
	path := waitForDelegateJournal(t, other, `"decision":"approved"`)
	// Approval is durable. Allow several lock polling intervals without releasing the holder.
	for deadline := time.Now().Add(200 * time.Millisecond); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		journal, err := os.ReadFile(path)
		if err != nil || strings.Contains(string(journal), `"type":"tool.started"`) {
			t.Fatalf("independent mutation started while the writer held the checkout: %v\n%s", err, journal)
		}
		holder.content("other.txt", "original independent\n")
	}
	letWriterFinish()
	review()
	holder.content("other.txt", "original independent\n")
	approve(terminal)
	finishedSession(t, []byte(wait(0)), "holder complete")
	toolHistory(t, other, otherWait(0), "completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	holder.content("writer.txt", "second writer\n")
	holder.content("other.txt", "independent write\n")
}

func waitForDelegateJournal(t *testing.T, c cliFixture, marker string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		paths, err := filepath.Glob(c.logPath("*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			journal, err := os.ReadFile(path)
			if err == nil && strings.Contains(string(journal), marker) {
				return path
			}
		}
	}
	t.Fatalf("journal never recorded %s", marker)
	return ""
}
