//go:build darwin || linux

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Drain diagnostics while no prompt is expected, and join the PTY reader even
// on failure. No unattended reader survives a test or competes with a review.
func drainAutoWriteTTY(t *testing.T, terminal *os.File) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); _, _ = io.Copy(io.Discard, terminal) }()
	t.Cleanup(func() { _ = terminal.Close(); <-done })
}

func TestAutoWriteCLIRecordsSessionAuthorizationAndCompletedDiff(t *testing.T) {
	c := newCLI(t)
	c.file("work.txt", "before\n")
	server := editServer(t, []obj{editCall("edit", "work.txt", "after\n")}, func(results obj) {
		if result := results["edit"].(obj); result["content"] != "session auto-write edit applied" || result["error"] != nil {
			t.Errorf("auto-write result misrepresents authorization: %v", results)
		}
	})
	terminal, _, wait := startTTYRun(t, c.cmd(server.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "edit work.txt"))
	drainAutoWriteTTY(t, terminal)
	events := wait(0)
	c.content("work.txt", "after\n")
	id := events[len(events)-1]["session_id"].(string)
	assertAutoWriteEvidence(t, c, id)
}

func assertAutoWriteEvidence(t *testing.T, c cliFixture, id string) {
	t.Helper()
	history, raw := c.session(id)
	var authorization, start, completed obj
	for _, event := range history {
		switch event["type"] {
		case "approval.requested", "approval.decided":
			t.Fatalf("session authorization was presented as human approval: %s", raw)
		case "edit.authorized":
			authorization = event
		case "tool.started":
			start = event
		case "tool.completed":
			completed = event
		}
	}
	if authorization == nil || start == nil || completed == nil || start["parent"] != authorization["id"] || completed["parent"] != start["id"] || authorization["data"].(obj)["mode"] != "session-auto-write" {
		t.Fatalf("missing distinct authorization/start/result chain: %s", raw)
	}
	result := completed["data"].(obj)["result"].(obj)
	diff, ok := result["edit"].(obj)
	if !ok || diff["path"] != "work.txt" || diff["before"] != "before\n" || diff["after"] != "after\n" || diff["authorization"] != "session-auto-write" {
		t.Fatalf("missing completed diff: %v", result)
	}
	cp := checkpointList(t, c, id)
	if len(cp) != 1 || cp[0]["path"] != "work.txt" || cp[0]["status"] != "completed" {
		t.Fatalf("missing attributable checkpoint: %v", cp)
	}
}
func TestAutoWriteTUIShowsModeAndCompletedDiffWithoutPrompt(t *testing.T) {
	c := newCLI(t)
	c.file("work.txt", "before\n")
	server := editServer(t, []obj{editCall("edit", "work.txt", "after\n")}, func(obj) {})
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
	p.seeFlow("session auto-write")
	p.keys("edit work.txt\r")
	p.see("task.finished: completed")
	p.seeFlow(`- "before\n"`)
	p.seeFlow(`+ "after\n"`)
	p.await("no approval prompt", func(screen, raw string) bool {
		return !strings.Contains(raw, "Review pending:") && strings.Contains(screen, "auto-write")
	})
	c.content("work.txt", "after\n")
	p.keys("\x04")
	p.restored(0)
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("sessions: %v %v", entries, err)
	}
	assertAutoWriteEvidence(t, c, entries[0].Name())
}

func TestAutoWriteCannotEnableCommandsOrPublishGitInEitherPresentation(t *testing.T) {
	for _, presentation := range []string{"cli", "tui"} {
		t.Run(presentation, func(t *testing.T) {
			c, workspace := worktreeFixture(t)
			c.file("work.txt", "before\n")
			c.file("unrelated.txt", "baseline\n")
			worktreeGit(t, workspace, "add", ".")
			worktreeGit(t, workspace, "commit", "-qm", "baseline")
			c.file("unrelated.txt", "user staged\n")
			worktreeGit(t, workspace, "add", "unrelated.txt")
			head := worktreeGit(t, workspace, "rev-parse", "HEAD")
			indexPath := filepath.Join(workspace, ".git", "index")
			index, err := os.ReadFile(indexPath)
			if err != nil {
				t.Fatal(err)
			}
			server := toolServer(t, "read_file", []obj{
				editCall("edit", "work.txt", "after\n"), requestCheck("check"),
				toolCall("shell", "shell", `{"command":"touch forbidden.marker"}`),
				toolCall("commit", "git.commit", `{"message":"unauthorized"}`),
				toolCall("push", "git.push", `{}`),
			}, func(results obj) {
				if !strings.Contains(results["check"].(obj)["error"].(string), "Git approval boundary") {
					t.Errorf("auto-write enabled prohibited check: %v", results)
				}
				for _, id := range []string{"shell", "commit", "push"} {
					if results[id].(obj)["error"] == nil {
						t.Errorf("auto-write granted %s: %v", id, results)
					}
				}
			})
			argv := projectCheckArgv("pass", "must not execute")
			if presentation == "cli" {
				terminal, _, wait := startTTYRun(t, configuredCheck(c.cmd(server.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "edit but do not publish"), argv...))
				drainAutoWriteTTY(t, terminal)
				wait(0)
			} else {
				p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write"); configuredCheck(cmd, argv...) })
				p.keys("edit but do not publish\r")
				p.see("task.finished: completed")
				p.keys("\x04")
				p.restored(0)
			}
			c.content("work.txt", "after\n")
			c.content("unrelated.txt", "user staged\n")
			currentIndex, err := os.ReadFile(indexPath)
			if err != nil || !bytes.Equal(currentIndex, index) || worktreeGit(t, workspace, "rev-parse", "HEAD") != head {
				t.Fatalf("auto-write changed HEAD/index: %v", err)
			}
			for _, marker := range []string{"check.marker", "forbidden.marker"} {
				if _, err := os.Stat(filepath.Join(workspace, marker)); !os.IsNotExist(err) {
					t.Fatalf("prohibited command ran: %s %v", marker, err)
				}
			}
		})
	}
}

func TestAutoWriteKeepsProjectCheckApprovalInBothPresentations(t *testing.T) {
	for _, presentation := range []string{"cli", "tui"} {
		t.Run(presentation, func(t *testing.T) {
			c := newCLI(t)
			c.file("work.txt", "before\n")
			server := toolServer(t, "run_project_check", []obj{editCall("edit", "work.txt", "after\n"), requestCheck("check")}, func(results obj) {
				if results["edit"].(obj)["error"] != nil || results["check"].(obj)["error"] != "action denied" {
					t.Errorf("wrong edit/command policy: %v", results)
				}
			})
			argv := projectCheckArgv("pass", "must never execute")
			if presentation == "cli" {
				terminal, review, wait := startTTYRun(t, configuredCheck(c.cmd(server.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "edit and check"), argv...))
				shown := review()
				if !strings.Contains(shown, "Run project check") || strings.Contains(shown, "complete replacement") || !strings.Contains(shown, "session auto-write") {
					t.Fatalf("wrong command review/mode: %s", shown)
				}
				c.content("work.txt", "after\n")
				_, _ = terminal.WriteString("no\n")
				wait(0)
			} else {
				p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write"); configuredCheck(cmd, argv...) })
				p.keys("edit and check\r")
				p.see("Review pending: check")
				c.content("work.txt", "after\n")
				p.keys("\x12")
				p.see("Run project check")
				p.keys("n")
				p.see("task.finished: completed")
				p.keys("\x04")
				p.restored(0)
			}
			if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
				t.Fatalf("denied command executed: %v", err)
			}
			entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
			if err != nil || len(entries) != 1 {
				t.Fatalf("sessions: %v %v", entries, err)
			}
			history, raw := c.session(entries[0].Name())
			var starts, denials int
			for _, e := range history {
				if e["type"] == "tool.started" {
					starts++
					if e["data"].(obj)["name"] != "edit_file" {
						t.Fatalf("denied check started: %s", raw)
					}
				}
				if e["type"] == "approval.decided" && e["data"].(obj)["decision"] == "denied" {
					denials++
				}
			}
			if starts != 1 || denials != 1 {
				t.Fatalf("missing effect/denial evidence: %s", raw)
			}
		})
	}
}

func TestAutoWriteResumeOptInIsRefusedWithoutAppending(t *testing.T) {
	c := newCLI(t)
	id := completedRun(t, c)
	_, before := c.session(id)
	refusedTUIResume(t, c.cmd("", "tui", "--resume", id, "--auto-write"), "requires a fresh main-agent session")
	out := expectExit(t, c.cmd("", "resume", "--auto-write", id), 1)
	if len(out) != 0 {
		t.Fatalf("unexpected output: %s", out)
	}
	if _, got := c.session(id); got != before {
		t.Fatal("refused opt-in changed durable history")
	}
}

func TestAutoWriteNeverSurvivesCLIOrTUIResume(t *testing.T) {
	for _, source := range []string{"cli", "tui"} {
		for _, destination := range []string{"cli", "tui"} {
			t.Run(source+"-to-"+destination, func(t *testing.T) {
				c := newCLI(t)
				c.file("work.txt", "before\n")
				initial := editServer(t, []obj{editCall("initial", "work.txt", "after\n")}, func(obj) {})
				var id string
				if source == "cli" {
					terminal, _, wait := startTTYRun(t, c.cmd(initial.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "initial edit"))
					drainAutoWriteTTY(t, terminal)
					events := wait(0)
					id = events[len(events)-1]["session_id"].(string)
				} else {
					p := startTUI(t, c, initial.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
					p.keys("initial edit\r")
					p.see("task.finished: completed")
					p.keys("\x04")
					p.restored(0)
					entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
					if err != nil || len(entries) != 1 {
						t.Fatalf("sessions: %v (%v)", entries, err)
					}
					id = entries[0].Name()
				}
				assertAutoWriteEvidence(t, c, id)
				c.file("work.txt", "USER SENTINEL\n")
				_, before := c.session(id)
				var requests atomic.Int32
				followup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body := readRequest(t, r)
					if requests.Add(1) == 1 {
						assertPairedCalls(t, body, "initial")
						complete(w, []obj{editCall("fresh-edit", "work.txt", "must not apply\n")}, nil)
						return
					}
					if toolResults(t, body)["fresh-edit"].(obj)["error"] != "action denied" {
						t.Error("fresh edit was not denied")
					}
					answer(w, "Denied fresh edit.", nil)
				}))
				t.Cleanup(followup.Close)
				if destination == "tui" {
					p := startTUI(t, c, followup.URL, resumeTUIArgs(id))
					p.see("per-edit approval")
					if _, got := c.session(id); got != before || requests.Load() != 0 {
						t.Fatal("idle reopen dispatched work")
					}
					p.keys("fresh edit\r")
					p.see("Review pending: fresh-edit")
					p.keys("\x12")
					p.seeFlow(`- "USER SENTINEL\n"`)
					c.content("work.txt", "USER SENTINEL\n")
					p.keys("n")
					p.see("task.finished: completed")
					p.keys("\x04")
					p.restored(0)
				} else {
					idleSession(t, "jsonl", expectExit(t, c.cmd(followup.URL, "resume", "--output", "jsonl", id), 0))
					if _, got := c.session(id); got != before || requests.Load() != 0 {
						t.Fatal("idle reopen dispatched work")
					}
					terminal, review, wait := startTTYCommand(t, c.cmd(followup.URL, "resume", "--workflow", "direct", "--output", "jsonl", id))
					_, _ = terminal.WriteString("fresh edit\n")
					if shown := review(); !strings.Contains(shown, `"USER SENTINEL\n"`) {
						t.Fatalf("not exact review: %s", shown)
					}
					c.content("work.txt", "USER SENTINEL\n")
					_, _ = terminal.WriteString("no\n\x04")
					wait(0)
				}
				c.content("work.txt", "USER SENTINEL\n")
				history, raw := c.session(id)
				var starts, authorizations, denials int
				for _, e := range history {
					switch e["type"] {
					case "tool.started":
						starts++
					case "edit.authorized":
						authorizations++
					case "approval.decided":
						if e["data"].(obj)["decision"] == "denied" {
							denials++
						}
					}
				}
				if starts != 1 || authorizations != 1 || denials != 1 {
					t.Fatalf("replayed or inherited authority: %s", raw)
				}
			})
		}
	}
}
