package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceCheckpointReviewAndUndo(t *testing.T) {
	c := newCLI(t)
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = c.workspace
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	local := func(args ...string) string {
		t.Helper()
		out, err := c.cmd("", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("thras %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	git("-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "--allow-empty", "-qm", "baseline")
	c.file("work.txt", "staged\nold\n")
	git("add", "work.txt")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))
	git("update-index", "--add", "--cacheinfo", "160000,"+head+",vendor/submodule")
	if err := os.MkdirAll(filepath.Join(c.workspace, "vendor/submodule"), 0700); err != nil {
		t.Fatal(err)
	}
	index := git("ls-files", "--stage")
	c.file("work.txt", "dirty baseline\nold\n")
	c.file("untracked.txt", "my draft\n")
	if err := os.Chmod(filepath.Join(c.workspace, "work.txt"), 0751); err != nil {
		t.Fatal(err)
	}
	server := editServer(t, []obj{editCall("write", "work.txt", "dirty baseline\nnew\n")}, func(results obj) {
		if results["write"].(obj)["error"] != nil {
			t.Errorf("edit failed: %v", results)
		}
	})
	terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Update work.txt"))
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	id := events[len(events)-1]["session_id"].(string)
	var list []struct{ ID, Path, Status string }
	if err := json.Unmarshal([]byte(local("checkpoint", "list", "--session", id)), &list); err != nil || len(list) != 1 || list[0].Path != "work.txt" || list[0].Status != "completed" {
		t.Fatalf("checkpoint list: %#v (%v)", list, err)
	}
	c.file("work.txt", "later user edit\nnew\n")
	patch := local("diff", "--session", id)
	if !strings.Contains(patch, "-old\n+new\n") || strings.Contains(patch, "later user edit") || strings.Contains(patch, "+dirty baseline") {
		t.Fatalf("wrong patch: %s", patch)
	}
	if status := local("git", "status"); !strings.Contains(status, "AM work.txt") || !strings.Contains(status, "?? untracked.txt") || !strings.Contains(status, "A  vendor/submodule") {
		t.Fatalf("wrong live status: %s", status)
	}
	if out, err := c.cmd("", "undo", "--checkpoint", list[0].ID).CombinedOutput(); err == nil || !strings.Contains(string(out), "stale") {
		t.Fatalf("stale undo: %v %s", err, out)
	}
	c.content("work.txt", "later user edit\nnew\n")
	foreign := c.cmd("", "undo", "--checkpoint", list[0].ID)
	foreign.Dir = t.TempDir()
	if out := workspaceExit(t, foreign, 1); !strings.Contains(out, "original workspace") {
		t.Fatalf("foreign workspace accepted: %s", out)
	}
	c.file("work.txt", "dirty baseline\nnew\n")
	path := filepath.Join(c.workspace, "work.txt")
	if err := os.Chmod(path, 0751|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSetgid != 0 {
		if out := workspaceExit(t, c.cmd("", "undo", "--checkpoint", list[0].ID), 1); !strings.Contains(out, "stale") {
			t.Fatalf("undo accepted a later special-mode change: %s", out)
		}
	}
	if err := os.Chmod(path, 0751); err != nil {
		t.Fatal(err)
	}
	local("undo", "--checkpoint", list[0].ID)
	c.content("work.txt", "dirty baseline\nold\n")
	c.content("untracked.txt", "my draft\n")
	if info, err := os.Stat(filepath.Join(c.workspace, "work.txt")); err != nil || info.Mode().Perm() != 0751 {
		t.Fatalf("mode after undo: %v %v", info, err)
	}
	if got := git("ls-files", "--stage"); got != index {
		t.Fatalf("index changed: %s != %s", got, index)
	}
	if patch := local("diff", "--session", id); patch != "" {
		t.Fatalf("reverted edit attributed: %q", patch)
	}
}

func checkpointList(t *testing.T, c cliFixture, id string) []obj {
	t.Helper()
	out := expectExit(t, c.cmd("", "checkpoint", "list", "--session", id), 0)
	var list []obj
	if err := json.Unmarshal(out, &list); err != nil {
		t.Fatalf("invalid checkpoint list: %v: %s", err, out)
	}
	return list
}

func TestWorkspaceCheckpointChainAndAmbiguity(t *testing.T) {
	for _, intervening := range []bool{false, true} {
		name := "chain"
		if intervening {
			name = "ambiguous"
		}
		t.Run(name, func(t *testing.T) {
			c := newCLI(t)
			c.file("work", "user base\nold\n")
			var round atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readRequest(t, r)
				switch round.Add(1) {
				case 1:
					complete(w, []obj{editCall("first", "work", "user base\nfirst\n")}, nil)
				case 2:
					prefix := "user base\n"
					if intervening {
						prefix = "intervening user edit\n"
						if err := os.WriteFile(filepath.Join(c.workspace, "work"), []byte(prefix+"first\n"), 0600); err != nil {
							t.Error(err)
						}
					}
					complete(w, []obj{editCall("second", "work", prefix+"second\n")}, nil)
				case 3:
					for id, result := range toolResults(t, body) {
						if result.(obj)["error"] != nil {
							t.Errorf("%s failed: %v", id, result)
						}
					}
					answer(w, "two edits", nil)
				default:
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			tty, review, wait := startTTYCommand(t, c.cmd(server.URL, "run", "--output", "jsonl", "Update work twice"))
			for range 2 {
				review()
				if _, err := tty.WriteString("yes\n"); err != nil {
					t.Fatal(err)
				}
			}
			id := finishedSession(t, []byte(wait(0)), "two edits")
			list := checkpointList(t, c, id)
			if len(list) != 2 {
				t.Fatalf("wrong checkpoint list: %v", list)
			}
			first, second := list[0]["id"].(string), list[1]["id"].(string)
			undo := func(id string, exit int) string {
				t.Helper()
				return workspaceExit(t, c.cmd("", "undo", "--checkpoint", id), exit)
			}
			patch := string(expectExit(t, c.cmd("", "diff", "--session", id), 0))
			if intervening {
				if !strings.Contains(patch, `"work": ambiguous`) || strings.Contains(patch, "intervening user edit") || strings.Contains(patch, "@@") {
					t.Fatalf("attributed ambiguous path: %s", patch)
				}
				if out := undo(second, 1); !strings.Contains(out, "ambiguous") {
					t.Fatalf("ambiguous undo: %s", out)
				}
				c.content("work", "intervening user edit\nsecond\n")
				return
			}
			if !strings.Contains(patch, "-old\n+second\n") || strings.Contains(patch, "+first") {
				t.Fatalf("incorrect combined patch: %s", patch)
			}
			if out := undo(first, 1); !strings.Contains(out, "newest unreverted") {
				t.Fatalf("older checkpoint: %s", out)
			}
			undo(second, 0)
			c.content("work", "user base\nfirst\n")
			original := filepath.Join(c.workspace, "work")
			if err := os.Rename(original, original+".saved"); err != nil {
				t.Fatal(err)
			}
			c.file("work", "user base\nfirst\n")
			if out := undo(first, 1); !strings.Contains(out, "stale") {
				t.Fatalf("identical replacement was not refused: %s", out)
			}
			if err := os.Rename(original+".saved", original); err != nil {
				t.Fatal(err)
			}
			undo(first, 0)
			c.content("work", "user base\nold\n")
		})
	}
}

func TestWorkspaceInterruptedEditAndUndo(t *testing.T) {
	binary := buildPreAppendCrashCLI(t, `if kind == "workspace.undo.completed" { stop() }
		if kind == "tool.completed" {
			var result map[string]json.RawMessage
			if json.Unmarshal(encoded, &result) == nil && string(result["call_id"]) == "\"workspace-crash-edit\"" { stop() }
		}`)
	setCrash := func(cmd *exec.Cmd) *exec.Cmd { cmd.Path = binary; return cmd }
	approve := func(t *testing.T, c cliFixture, server *httptest.Server, crash bool) (*exec.Cmd, func(int) string) {
		t.Helper()
		cmd := c.cmd(server.URL, "run", "--output", "jsonl", "Change workspace file")
		if crash {
			setCrash(cmd)
		}
		tty, review, wait := startTTYCommand(t, cmd)
		review()
		if _, err := tty.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
		return cmd, wait
	}
	killStopped := func(t *testing.T, cmd *exec.Cmd) {
		t.Helper()
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err == nil {
			t.Fatal("expected SIGKILL")
		}
	}
	onlySession := func(t *testing.T, c cliFixture) string {
		t.Helper()
		entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
		if err != nil || len(entries) != 1 {
			t.Fatalf("expected one session: %v %v", entries, err)
		}
		return entries[0].Name()
	}
	t.Run("edit result withheld serializes sessions", func(t *testing.T) {
		c := newCLI(t)
		c.file("work", "old\n")
		first := editServer(t, []obj{editCall("workspace-crash-edit", "work", "first\n")}, func(obj) { t.Error("interrupted invocation must not continue") })
		cmd, _ := approve(t, c, first, true)
		waitM3CrashStop(t, cmd)
		c.content("work", "first\n")
		id := onlySession(t, c)
		list := checkpointList(t, c, id)
		if len(list) != 1 || list[0]["status"] != "unknown" || list[0]["path"] != "work" {
			t.Fatalf("interrupted edit not unknown: %v", list)
		}
		cp := list[0]["id"].(string)
		second := editServer(t, []obj{editCall("next", "work", "second\n")}, func(results obj) {
			if results["next"].(obj)["error"] != nil {
				t.Errorf("second edit: %v", results)
			}
		})
		_, wait := approve(t, c, second, false)
		deadline := time.Now().Add(2 * time.Second)
		for !secondDecided(t, c, id) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if !secondDecided(t, c, id) {
			t.Fatal("second session never recorded approval")
		}
		c.content("work", "first\n")
		killStopped(t, cmd)
		wait(0)
		c.content("work", "second\n")
		if patch := string(expectExit(t, c.cmd("", "diff", "--session", id), 0)); !strings.Contains(patch, `"work": unknown outcome`) || strings.Contains(patch, "+first") {
			t.Fatalf("unknown edit attributed: %s", patch)
		}
		if undo := workspaceExit(t, c.cmd("", "undo", "--checkpoint", cp), 1); !strings.Contains(undo, "unknown outcome") {
			t.Fatalf("unknown edit accepted: %s", undo)
		}
	})
	t.Run("undo result withheld", func(t *testing.T) {
		c := newCLI(t)
		c.file("work", "old\n")
		server := editServer(t, []obj{editCall("completed", "work", "new\n")}, func(obj) {})
		_, wait := approve(t, c, server, false)
		id := finishedSession(t, []byte(wait(0)), "Tool outcome received.")
		cp := checkpointList(t, c, id)[0]["id"].(string)
		cmd := setCrash(c.cmd("", "undo", "--checkpoint", cp))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		waitM3CrashStop(t, cmd)
		c.content("work", "old\n")
		killStopped(t, cmd)
		if list := checkpointList(t, c, id); list[0]["status"] != "undo unknown" {
			t.Fatalf("interrupted restore not unknown: %v", list)
		}
		if out := workspaceExit(t, c.cmd("", "undo", "--checkpoint", cp), 1); !strings.Contains(out, "unknown outcome") {
			t.Fatalf("unknown restore unexpectedly retried: %s", out)
		}
		c.file("work", "after interruption\n")
		resume := c.cmd("", "resume", id)
		resume.Stdin = strings.NewReader("")
		if out := workspaceExit(t, resume, 0); !strings.Contains(out, `Affected path: "work"`) {
			t.Fatalf("resume omitted interrupted restore: %s", out)
		}
		c.content("work", "after interruption\n")
	})
}

func secondDecided(t *testing.T, c cliFixture, exclude string) bool {
	t.Helper()
	dir := filepath.Join(c.home, "state", "thras", "sessions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() == exclude {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name(), "session.jsonl"))
		if err == nil && strings.Contains(string(data), `"decision":"approved"`) {
			return true
		}
	}
	return false
}

func workspaceExit(t *testing.T, cmd *exec.Cmd, code int) string {
	t.Helper()
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("wanted exit %d: %v\n%s", code, err, out)
	}
	return string(out)
}
