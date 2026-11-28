package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

type commitFixture struct {
	cliFixture
	git func(...string) string
}

func newCommitFixture(t *testing.T, gitBacked bool) commitFixture {
	t.Helper()
	c := newCLI(t)
	git := func(args ...string) string { return worktreeGit(t, c.workspace, args...) }
	c.file("AGENTS.md", "Keep unrelated edits separate.\n")
	c.file("spec.md", "Replace old with new in work.txt.\n")
	c.file("work.txt", "old\n")
	c.file("staged.txt", "base staged\n")
	c.file("unstaged.txt", "base unstaged\n")
	if gitBacked {
		git("init", "-q")
		git("config", "user.name", "Fixture")
		git("config", "user.email", "fixture@example.test")
		git("add", ".")
		git("commit", "-qm", "baseline")
	}
	return commitFixture{c, git}
}

func (c commitFixture) review() (string, string) {
	c.t.Helper()
	implementation := editServer(c.t, []obj{editCall("write", "work.txt", "new\n")}, func(results obj) {
		if results["write"].(obj)["error"] != nil {
			c.t.Errorf("edit failed: %v", results)
		}
	})
	terminal, show, wait := startTTYRun(c.t, c.cmd(implementation.URL, "run", "--output", "jsonl", "Update work.txt"))
	show()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		c.t.Fatal(err)
	}
	events := wait(0)
	source := events[len(events)-1]["session_id"].(string)
	reviewer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(c.t, r)
		answer(w, `{"spec_compliance":"Matches the spec","code_quality":"No issues found"}`, nil)
	}))
	defer reviewer.Close()
	out, _ := worktreeRun(c.t, c.cmd(reviewer.URL, "review", "run", "--spec", "spec.md", source), 0)
	var report session.ReviewReport
	if err := json.Unmarshal(out, &report); err != nil || report.SessionID == "" || !strings.Contains(report.Inputs.Patch, "-old\n+new\n") {
		c.t.Fatalf("bad pinned review: %s (%v)", out, err)
	}
	return source, report.SessionID
}

func (c commitFixture) runGate(exit int, operation, id string, args ...string) (session.Gate, string) {
	c.t.Helper()
	out, stderr := worktreeRun(c.t, c.cmd("", append([]string{"commit", operation, "--session", id}, args...)...), exit)
	var gate session.Gate
	if len(out) != 0 {
		if err := json.Unmarshal(out, &gate); err != nil {
			c.t.Fatalf("invalid commit gate: %s (%v)", out, err)
		}
	}
	return gate, stderr
}

func (c commitFixture) propose(exit int, source, review string) (session.Gate, string) {
	c.t.Helper()
	return c.runGate(exit, "propose", source, "--review", review, "--message", "Only the reviewed unit")
}

func TestM6CommitPreservesOtherWorkAndDoesNotRunGitHelpers(t *testing.T) {
	for _, detached := range []bool{false, true} {
		name := "branch"
		if detached {
			name = "detached"
		}
		t.Run(name, func(t *testing.T) {
			c := newCommitFixture(t, true)
			if detached {
				c.git("switch", "--detach", "HEAD")
			}
			c.file("staged.txt", "user staged\n")
			c.git("add", "staged.txt")
			c.file("staged.txt", "user changes atop staged\n")
			c.file("unstaged.txt", "user unstaged\n")
			c.file("draft.txt", "user untracked\n")
			source, review := c.review()
			marker := filepath.Join(c.workspace, "helper-ran")
			trap := "touch " + marker
			c.file(".git/hooks/reference-transaction", "#!/bin/sh\n"+trap+"\n")
			if err := os.Chmod(filepath.Join(c.workspace, ".git/hooks/reference-transaction"), 0700); err != nil {
				t.Fatal(err)
			}
			c.git("config", "core.fsmonitor", trap)
			c.git("config", "filter.trap.clean", trap)
			c.git("config", "filter.trap.required", "true")
			c.git("config", "commit.gpgSign", "true")
			c.git("config", "gpg.program", marker)
			c.file(".gitattributes", "work.txt filter=trap\n")
			base := c.git("rev-parse", "HEAD")
			indexPath := filepath.Join(c.workspace, ".git/index")
			index := worktreeContents(t, indexPath)
			gate, _ := c.propose(3, source, review)
			pending, _ := c.runGate(3, "status", source)
			if pending.ID != gate.ID || pending.Fingerprint != gate.Fingerprint || pending.Status != session.GatePending ||
				!strings.Contains(string(gate.Action), "No check ran against the exact candidate tree") || !strings.Contains(strings.ToLower(string(gate.Action)), "no check ran") {
				t.Fatalf("unexpected proposal: %#v %s", gate, gate.Action)
			}
			c.runGate(1, "approve", source, "--fingerprint", "wrong")
			if !bytes.Equal(worktreeContents(t, indexPath), index) || c.git("rev-parse", "HEAD") != base {
				t.Fatal("show, propose or mismatched approval changed Git state")
			}
			finished, _ := c.runGate(0, "approve", source, "--fingerprint", gate.Fingerprint)
			worktreeAbsent(t, marker)
			c.git("config", "core.fsmonitor", "false") // independent Git inspection must not run the trap
			var outcome struct{ Commit string }
			var action struct {
				Tree string `json:"candidate_tree"`
			}
			if json.Unmarshal(finished.Outcome, &outcome) != nil || json.Unmarshal(gate.Action, &action) != nil || finished.Status != session.GateFinished {
				t.Fatalf("unexpected commit outcome: %s %s", finished.Status, finished.Outcome)
			}
			for _, check := range []struct{ got, want string }{
				{c.git("rev-parse", "HEAD"), outcome.Commit},
				{c.git("rev-parse", "HEAD^{tree}"), action.Tree},
				{c.git("rev-parse", "HEAD^"), base},
				{c.git("diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"), "work.txt"},
				{c.git("log", "-1", "--format=%s"), "Only the reviewed unit"},
				{c.git("show", "HEAD:work.txt"), "new"},
			} {
				if check.got != check.want {
					t.Errorf("published Git value: got %q, want %q", check.got, check.want)
				}
			}
			if paths, blob := c.git("diff", "--cached", "--name-only"), c.git("show", ":staged.txt"); paths != "staged.txt" || blob != "user staged" {
				t.Fatalf("unrelated index entry changed: staged paths %q, blob %q", paths, blob)
			}
			c.content("staged.txt", "user changes atop staged\n")
			c.content("unstaged.txt", "user unstaged\n")
			c.content("draft.txt", "user untracked\n")
			worktreeAbsent(t, marker)
			c.runGate(1, "approve", source, "--fingerprint", gate.Fingerprint)
		})
	}
}

func TestM6CommitRefusesOverlapAndStaleProposals(t *testing.T) {
	t.Run("plain directory", func(t *testing.T) {
		c := newCommitFixture(t, false)
		source, review := c.review()
		if _, errText := c.propose(1, source, review); !strings.Contains(errText, "Git checkout") {
			t.Fatal(errText)
		}
	})
	t.Run("preexisting overlap", func(t *testing.T) {
		c := newCommitFixture(t, true)
		c.file("work.txt", "user dirt\nold\n")
		source, review := c.review()
		if _, errText := c.propose(1, source, review); !strings.Contains(errText, "overlaps") {
			t.Fatal(errText)
		}
	})
	for _, tc := range []struct {
		name, diagnostic string
		change           func(commitFixture)
	}{
		{"index", "index changed", func(c commitFixture) { c.file("draft.txt", "new\n"); c.git("add", "draft.txt") }},
		{"branch at same base", "branch", func(c commitFixture) { c.git("symbolic-ref", "HEAD", "refs/heads/alternate") }},
		{"base", "base", func(c commitFixture) { c.git("commit", "--allow-empty", "-qm", "concurrent commit") }},
		{"reviewed file", "drifted", func(c commitFixture) { c.file("work.txt", "overlap\n") }},
		{"index lock", "cannot lock", func(c commitFixture) { c.file(".git/index.lock", "concurrent writer") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCommitFixture(t, true)
			c.git("branch", "alternate")
			source, review := c.review()
			gate, _ := c.propose(3, source, review)
			tc.change(c)
			head := c.git("rev-parse", "HEAD")
			index := filepath.Join(c.workspace, ".git/index")
			before := worktreeContents(t, index)
			if _, errText := c.runGate(1, "approve", source, "--fingerprint", gate.Fingerprint); !strings.Contains(errText, tc.diagnostic) {
				t.Fatal(errText)
			}
			if c.git("rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, index), before) {
				t.Fatal("ref or index changed on stale approval")
			}
			c.runGate(3, "status", source)
		})
	}
}

func TestM6CommitDoesNotReplayRecordedStart(t *testing.T) {
	c := newCommitFixture(t, true)
	source, review := c.review()
	gate, _ := c.propose(3, source, review)
	base := c.git("rev-parse", "HEAD")
	binary := buildPreAppendCrashCLI(t, `if kind == "gate.finished" { stop() }`)
	cmd := c.cmd("", "commit", "approve", "--session", source, "--fingerprint", gate.Fingerprint)
	cmd.Path = binary
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait() // Drain captured output, including when Wait4 observed an early exit.
		}
		if t.Failed() {
			t.Logf("crash fixture child stdout:\n%s\ncrash fixture child stderr:\n%s", &stdout, &stderr)
		}
	})
	waitM3CrashStop(t, cmd)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("expected the stopped commit invocation to be killed")
	}
	committed := c.git("rev-parse", "HEAD")
	if committed == base || c.git("rev-parse", "HEAD^") != base || c.git("show", "HEAD:work.txt") != "new" {
		t.Fatal("fixture did not interrupt between commit publication and durable outcome")
	}
	unknown, _ := c.runGate(1, "status", source)
	if unknown.Status != session.GateUnknown || unknown.ID != gate.ID {
		t.Fatalf("lost unknown outcome: %#v", unknown)
	}
	unknown, errText := c.runGate(1, "approve", source, "--fingerprint", gate.Fingerprint)
	if unknown.Status != session.GateUnknown || !strings.Contains(errText, "will not run") || c.git("rev-parse", "HEAD") != committed {
		t.Fatalf("unexpected replay response: %#v %s", unknown, errText)
	}
}
