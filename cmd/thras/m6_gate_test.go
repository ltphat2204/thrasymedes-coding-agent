package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"thrasymedes/internal/infrastructure/session"
)

// The verifier is a separate executable invocation and reads Git and files
// directly. The provider can neither run it nor choose its expectations.
func TestM6TwoTicketIndependentGate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("M6 independent verifier requires Node.js")
	}
	c, root := worktreeFixture(t)
	c.file("work.txt", "baseline\n")
	c.file("staged.txt", "baseline\n")
	c.file("unstaged.txt", "baseline\n")
	c.file("AGENTS.md", "Only edit work.txt. Keep one line.\n")
	c.file("first.md", "Set work.txt to first ticket.\n")
	c.file("second.md", "Set work.txt to second ticket.\n")
	c.file("tickets.json", `{"standards":["AGENTS.md"],"tickets":[
		{"id":"first","spec":"first.md","acceptance":["work.txt is first ticket"]},
		{"id":"second","depends_on":["first"],"spec":"second.md","acceptance":["work.txt is second ticket"]}]}`)
	worktreeGit(t, root, "add", ".")
	worktreeGit(t, root, "commit", "-qm", "baseline")
	base := worktreeGit(t, root, "rev-parse", "HEAD")
	c.file("staged.txt", "user staged\n")
	worktreeGit(t, root, "add", "staged.txt")
	c.file("unstaged.txt", "user unstaged\n")
	c.file("untracked.txt", "user untracked\n")

	start := time.Now()
	var requests atomic.Int32
	const findings = `{"spec_compliance":"Expected line is present.","code_quality":"Only the intended line changed."}`
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch requests.Add(1) {
		case 1:
			if !strings.Contains(body, "Set work.txt to first ticket") {
				t.Error("first ticket not dispatched")
			}
			complete(w, []obj{editCall("first-edit", "work.txt", "first ticket\n")}, nil)
		case 2:
			answer(w, "Implementation transcript marker for first unit 4187", nil)
		case 3:
			if strings.Contains(body, "transcript marker") || !strings.Contains(body, "+first ticket") {
				t.Error("first review was not fresh and pinned")
			}
			complete(w, []obj{editCall("review-write", "work.txt", "unexpected\n")}, nil)
		case 4:
			result, _ := toolResults(t, body)["review-write"].(obj)
			if e, _ := result["error"].(string); !strings.Contains(e, "read-only") {
				t.Errorf("reviewer edit not denied: %v", result)
			}
			answer(w, findings, nil)
		case 5:
			if !strings.Contains(body, "Set work.txt to second ticket") || !strings.Contains(body, "Ticket first completed") || strings.Contains(body, "transcript marker") {
				t.Error("second unit did not get a fresh handoff")
			}
			complete(w, []obj{editCall("second-edit", "work.txt", "second ticket\n")}, nil)
		case 6:
			answer(w, "Second unit implemented", nil)
		case 7:
			if !strings.Contains(body, "-first ticket") || !strings.Contains(body, "+second ticket") {
				t.Error("second review did not pin its own delta")
			}
			answer(w, findings, nil)
		default:
			t.Errorf("unexpected provider round %d", requests.Load())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer provider.Close()
	ttyRun := func(args ...string) string {
		t.Helper()
		tty, review, wait := startTTYCommand(t, c.cmd(provider.URL, args...))
		if shown := review(); !strings.Contains(shown, `Edit "work.txt"`) {
			t.Errorf("unexpected ordinary approval: %q", shown)
		}
		if _, err := tty.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
		return wait(3)
	}
	readGate := func(raw []byte) session.Gate {
		t.Helper()
		var g session.Gate
		if err := json.Unmarshal(raw, &g); err != nil || g.ID == "" || g.Fingerprint == "" {
			t.Fatalf("bad gate: %s (%v)", raw, err)
		}
		return g
	}
	readWait := func(output, kind string) session.Gate {
		t.Helper()
		m := regexp.MustCompile(`WAITING_APPROVAL ([0-9a-f]{32}:[0-9]+); action ` + kind + `; fingerprint ([0-9a-f]{64})`).FindStringSubmatch(output)
		if len(m) != 3 {
			t.Fatalf("expected %s gate: %s", kind, output)
		}
		gate := readGate(expectExit(t, c.cmd("", "gate", "show", m[1]), 0))
		if gate.Status != session.GatePending || gate.Kind != kind || gate.Fingerprint != m[2] {
			t.Fatalf("mismatched shown %s gate: %+v", kind, gate)
		}
		return gate
	}
	approveQA := func(g session.Gate) {
		t.Helper()
		if got := readGate(expectExit(t, c.cmd("", "gate", "approve", g.ID, g.Kind, g.Fingerprint), 0)); got.Status != session.GateApproved {
			t.Fatalf("QA not approved: %+v", got)
		}
	}
	approveCommit := func(g session.Gate) string {
		t.Helper()
		id, _, _ := strings.Cut(g.ID, ":")
		receipt := readGate(expectExit(t, c.cmd("", "commit", "approve", "--session", id, "--fingerprint", g.Fingerprint), 0))
		var result struct{ Commit string }
		if err := json.Unmarshal(receipt.Outcome, &result); err != nil || receipt.Status != session.GateFinished || result.Commit == "" {
			t.Fatalf("commit not confirmed: %+v (%v)", receipt, err)
		}
		return result.Commit
	}
	firstOut := ttyRun("workflow", "run", "tickets.json")
	flow := regexp.MustCompile(`Workflow run: ([0-9a-f]{32})`).FindStringSubmatch(firstOut)
	if len(flow) != 2 {
		t.Fatalf("workflow ID missing: %s", firstOut)
	}
	firstQA := readWait(firstOut, "qa")
	var child struct {
		Implementation string `json:"implementation_session"`
	}
	if err := json.Unmarshal(firstQA.Action, &child); err != nil || child.Implementation == "" {
		t.Fatalf("QA did not bind its implementation session: %s", firstQA.Action)
	}
	bypass := c.cmd(provider.URL, "resume", "--non-interactive", child.Implementation)
	bypass.Stdin = strings.NewReader("Start another edit before QA\n")
	_, stderr := worktreeRun(t, bypass, 1)
	if !strings.Contains(stderr, "owning workflow") || requests.Load() != 4 {
		t.Fatalf("standalone resume ignored the workflow boundary: %s", stderr)
	}
	resume := func(want int) string {
		return string(expectExit(t, c.cmd(provider.URL, "workflow", "resume", "--non-interactive", flow[1]), want))
	}
	if repeated := readWait(resume(3), "qa"); repeated.ID != firstQA.ID {
		t.Fatal("resume changed QA gate")
	}
	approveQA(firstQA)
	firstCommit := readWait(resume(3), "commit")
	if repeated := readWait(resume(3), "commit"); repeated.ID != firstCommit.ID {
		t.Fatal("resume changed commit gate")
	}
	if got := worktreeGit(t, root, "rev-parse", "HEAD"); got != base || requests.Load() != 4 {
		t.Fatalf("second ticket or automatic commit ran early: HEAD %s, requests %d", got, requests.Load())
	}
	// An unrelated user commit cannot clear the workflow boundary or be
	// mistaken for the previously reviewed candidate.
	tree := worktreeGit(t, root, "rev-parse", base+"^{tree}")
	unrelated := worktreeGit(t, root, "commit-tree", tree, "-p", base, "-m", "unrelated user commit")
	worktreeGit(t, root, "update-ref", "HEAD", unrelated, base)
	if still := readWait(resume(3), "commit"); still.ID != firstCommit.ID || requests.Load() != 4 {
		t.Fatal("an unrelated commit cleared the next writer")
	}
	firstID, _, _ := strings.Cut(firstCommit.ID, ":")
	expectExit(t, c.cmd("", "commit", "approve", "--session", firstID, "--fingerprint", firstCommit.Fingerprint), 1)
	worktreeGit(t, root, "update-ref", "HEAD", base, unrelated)
	first := approveCommit(firstCommit)
	secondQA := readWait(ttyRun("workflow", "resume", flow[1]), "qa")
	approveQA(secondQA)
	secondCommit := readWait(resume(3), "commit")
	second := approveCommit(secondCommit)
	if out := resume(0); !strings.Contains(out, "COMPLETED") || requests.Load() != 7 {
		t.Fatalf("unexpected completion: %s; requests=%d", out, requests.Load())
	}
	verifier, err := filepath.Abs("../../evals/m6/verify.mjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, verifier, root, base, first, second)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + cmd.Dir, "TMPDIR=" + os.TempDir()}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("independent verifier: %v\n%s", err, out)
	}
	t.Logf("workflow %s; QA gates %s and %s, commit gates %s and %s; two ordinary edit approvals; denied reviewer write; %d provider requests; HEAD %s → %s → %s; elapsed %s\n%s", flow[1], firstQA.ID, secondQA.ID, firstCommit.ID, secondCommit.ID, requests.Load(), base, first, second, time.Since(start).Round(time.Millisecond), out)
}
