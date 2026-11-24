package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
)

const twoTicketManifest = `{
 "standards":["AGENTS.md"],
 "tickets":[
   {"id":"second","depends_on":["first"],"spec":"second.md","acceptance":["second acceptance"]},
   {"id":"first","spec":"first.md","acceptance":["first acceptance"]}
 ]
}`

func ticketFixture(t *testing.T) cliFixture {
	c := newCLI(t)
	c.file("workflow.json", twoTicketManifest)
	c.file("AGENTS.md", "project standards")
	c.file("first.md", "first ticket spec")
	c.file("second.md", "second ticket spec")
	c.file("work.txt", "original")
	return c
}

func workflowGate(t *testing.T, c cliFixture, out []byte) (string, session.Gate) {
	t.Helper()
	m := regexp.MustCompile(`WAITING_APPROVAL ([a-f0-9]{32}):[0-9]+; action qa; fingerprint [a-f0-9]{64}`).FindSubmatch(out)
	if m == nil {
		t.Fatalf("missing QA wait: %s", out)
	}
	id := strings.Fields(string(m[0]))[1]
	var gate session.Gate
	shown, _ := worktreeRun(t, c.cmd("", "gate", "show", strings.TrimSuffix(id, ";")), 0)
	if err := json.Unmarshal(shown, &gate); err != nil {
		t.Fatal(err)
	}
	return string(m[1]), gate
}

func TestM6TicketWorkflowWaitsForQAAndStartsFreshDependent(t *testing.T) {
	c := ticketFixture(t)
	var n atomic.Int32
	findings := `{"spec_compliance":"spec finding","code_quality":"quality finding"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		require := func(parts ...string) {
			for _, part := range parts {
				if !strings.Contains(body, part) {
					t.Errorf("missing %q in provider request", part)
				}
			}
		}
		exclude := func(parts ...string) {
			for _, part := range parts {
				if strings.Contains(body, part) {
					t.Errorf("unexpected %q in provider request", part)
				}
			}
		}
		switch n.Add(1) {
		case 1:
			require("first ticket spec", "first acceptance")
			exclude("second ticket spec")
			complete(w, []obj{editCall("first-edit", "work.txt", "first result\n")}, nil)
		case 2:
			require("first-edit", "first result")
			complete(w, []obj{requestCheck("first-check")}, nil)
		case 3:
			require("first-check", "check stdout")
			answer(w, "first transcript marker", nil)
		case 4:
			require("first ticket spec", "first acceptance", "project standards", "read-only reviewer", "+first result", "passed", "historical verification only")
			exclude("first transcript marker", "second ticket spec")
			complete(w, []obj{editCall("review-write", "work.txt", "forbidden")}, nil)
		case 5:
			require("pinned review")
			answer(w, findings, nil)
		case 6:
			require("second ticket spec", "second acceptance", "Ticket first completed", "historical verification only", "passed", "Independent advisory review")
			exclude("first transcript marker", "review-write", "first-edit", "check stdout")
			complete(w, []obj{editCall("second-edit", "work.txt", "second result\n")}, nil)
		case 7:
			require("second-edit", "second result")
			answer(w, "second transcript marker", nil)
		case 8:
			require("second acceptance", "read-only reviewer", "-first result", "+second result")
			exclude("first transcript marker", "second transcript marker")
			answer(w, findings, nil)
		default:
			t.Error("unexpected provider request")
			http.Error(w, "unexpected request", 500)
		}
	}))
	defer server.Close()
	approveEdit := func(check bool, args ...string) []byte {
		t.Helper()
		cmd := c.cmd(server.URL, args...)
		if check {
			cmd = configuredCheck(cmd, projectCheckArgv("pass", "ticket fixture")...)
		}
		terminal, ask, wait := startTTYCommand(t, cmd)
		if shown := ask(); !strings.Contains(shown, "work.txt") {
			t.Fatalf("edit review missing path: %s", shown)
		}
		if _, err := terminal.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
		if check {
			if shown := ask(); !strings.Contains(shown, "Run project check") {
				t.Fatalf("missing check approval: %s", shown)
			}
			if _, err := terminal.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
		}
		return []byte(wait(3))
	}
	id, first := workflowGate(t, c, approveEdit(true, "workflow", "run", "workflow.json"))
	var firstQA app.TicketQAAction
	if err := json.Unmarshal(first.Action, &firstQA); err != nil {
		t.Fatal(err)
	}
	if firstQA.Ticket != "first" || firstQA.Implementation == firstQA.Review || firstQA.Findings.SpecCompliance != "spec finding" || firstQA.Findings.CodeQuality != "quality finding" {
		t.Fatalf("unexpected QA action: %+v", firstQA)
	}
	c.content("work.txt", "first result\n")
	_, waiting := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "workflow", "resume", "--non-interactive", id), 3))
	if waiting.ID != first.ID || n.Load() != 5 {
		t.Fatal("inspection/resume did not preserve the QA wait")
	}
	expectExit(t, c.cmd("", "gate", "approve", first.ID, "alignment", first.Fingerprint), 1)
	expectExit(t, c.cmd("", "gate", "approve", first.ID, "qa", first.Fingerprint), 0)
	if n.Load() != 5 {
		t.Fatal("gate decision dispatched a ticket")
	}
	c.file("work.txt", "changed outside the reviewed session\n")
	stale := c.cmd(server.URL, "workflow", "resume", "--non-interactive", id)
	var diagnostic strings.Builder
	stale.Stderr = &diagnostic
	expectExit(t, stale, 1)
	if !strings.Contains(diagnostic.String(), "reviewed ticket changes are stale") || n.Load() != 5 {
		t.Fatalf("stale QA evidence advanced: %s", diagnostic.String())
	}
	c.file("work.txt", "first result\n")
	_, second := workflowGate(t, c, approveEdit(false, "workflow", "resume", id))
	c.content("work.txt", "second result\n")
	var secondQA app.TicketQAAction
	if err := json.Unmarshal(second.Action, &secondQA); err != nil {
		t.Fatal(err)
	}
	if secondQA.Ticket != "second" || secondQA.Implementation == firstQA.Implementation || secondQA.Review == firstQA.Review || secondQA.Implementation == secondQA.Review {
		t.Fatalf("not a fresh dependent work unit: %+v", secondQA)
	}
	expectExit(t, c.cmd("", "gate", "approve", second.ID, "qa", second.Fingerprint), 0)
	for range 2 {
		if out := expectExit(t, c.cmd(server.URL, "workflow", "resume", "--non-interactive", id), 0); !strings.Contains(string(out), "COMPLETED") {
			t.Fatalf("missing completion: %s", out)
		}
	}
	if n.Load() != 8 {
		t.Fatalf("unexpected repeat work: %d", n.Load())
	}
}

func TestM6TicketWorkflowRejectionRequiresExplicitCorrection(t *testing.T) {
	c := ticketFixture(t)
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if strings.Contains(body, "second ticket spec") {
			t.Error("blocked dependent dispatched")
		}
		switch n.Add(1) {
		case 1:
			answer(w, "initial implementation", nil)
		case 2, 4:
			answer(w, `{"spec_compliance":"needs QA","code_quality":"advisory"}`, nil)
		case 3:
			if !strings.Contains(body, "QA rejected this ticket") {
				t.Error("missing explicit correction context")
			}
			answer(w, "corrected implementation", nil)
		default:
			t.Error("unexpected request")
			http.Error(w, "unexpected request", 500)
		}
	}))
	defer server.Close()
	id, g := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "workflow", "run", "--non-interactive", "workflow.json"), 3))
	expectExit(t, c.cmd("", "gate", "reject", g.ID, "qa", g.Fingerprint), 0)
	if out := expectExit(t, c.cmd(server.URL, "workflow", "resume", "--non-interactive", id), 1); !strings.Contains(string(out), "REJECTED") || n.Load() != 2 {
		t.Fatalf("QA rejection advanced: %s", out)
	}
	_, next := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "workflow", "resume", "--correct", "--non-interactive", id), 3))
	if next.ID == g.ID || next.Status != session.GatePending || n.Load() != 4 {
		t.Fatalf("correction did not request fresh QA: %+v", next)
	}
}

func TestM6ReadOnlyGitTicketDoesNotRequireCommit(t *testing.T) {
	c := ticketFixture(t)
	c.file("workflow.json", `{"standards":["AGENTS.md"],"tickets":[{"id":"read-only","spec":"first.md","acceptance":["inspect without changes"]}]}`)
	git := func(args ...string) string { return worktreeGit(t, c.workspace, args...) }
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "commit", "-qm", "baseline")
	head := git("rev-parse", "HEAD")
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		if rounds.Add(1) == 1 {
			answer(w, "Inspected without changes.", nil)
		} else {
			answer(w, `{"spec_compliance":"No writes.","code_quality":"No patch to review."}`, nil)
		}
	}))
	defer server.Close()
	id, gate := workflowGate(t, c, expectExit(t, c.cmd(server.URL, "workflow", "run", "--non-interactive", "workflow.json"), 3))
	expectExit(t, c.cmd("", "gate", "approve", gate.ID, gate.Kind, gate.Fingerprint), 0)
	out := expectExit(t, c.cmd(server.URL, "workflow", "resume", "--non-interactive", id), 0)
	if !strings.Contains(string(out), "COMPLETED") || git("rev-parse", "HEAD") != head || git("status", "--porcelain") != "" || rounds.Load() != 2 {
		t.Fatalf("read-only workflow did not complete without a commit: %s", out)
	}
}

func TestM6TicketWorkflowRejectsCyclesAndInvalidGitBeforeDispatch(t *testing.T) {
	for _, test := range []string{"cycle", "git"} {
		t.Run(test, func(t *testing.T) {
			c := ticketFixture(t)
			want := "cycle"
			if test == "git" {
				if err := os.Mkdir(filepath.Join(c.workspace, ".git"), 0700); err != nil {
					t.Fatal(err)
				}
				want = "commit proposals require a Git checkout root"
			} else {
				c.file("workflow.json", strings.Replace(twoTicketManifest, `"id":"first","spec"`, `"id":"first","depends_on":["second"],"spec"`, 1))
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("invalid workflow dispatched")
				http.Error(w, "unexpected", 500)
			}))
			defer server.Close()
			cmd := c.cmd(server.URL, "workflow", "run", "--non-interactive", "workflow.json")
			var stderr strings.Builder
			cmd.Stderr = &stderr
			expectExit(t, cmd, 1)
			if !strings.Contains(stderr.String(), want) {
				t.Fatalf("expected %q: %s", want, stderr.String())
			}
		})
	}
}
