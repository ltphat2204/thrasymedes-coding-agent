//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoWriteRestoreKeepsExplicitConflictAwarePolicyInBothPresentations(t *testing.T) {
	for _, presentation := range []string{"cli", "tui"} {
		t.Run(presentation, func(t *testing.T) {
			c, workspace := worktreeFixture(t)
			c.file("work.txt", "before\n")
			worktreeGit(t, workspace, "add", "work.txt")
			worktreeGit(t, workspace, "commit", "-qm", "baseline")
			head := worktreeGit(t, workspace, "rev-parse", "HEAD")
			indexPath := filepath.Join(workspace, ".git", "index")
			index := worktreeContents(t, indexPath)
			server := editServer(t, []obj{editCall("edit", "work.txt", "after\n")}, func(obj) {})
			var id string
			if presentation == "cli" {
				terminal, _, wait := startTTYRun(t, c.cmd(server.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "edit"))
				drainAutoWriteTTY(t, terminal)
				events := wait(0)
				id = events[len(events)-1]["session_id"].(string)
			} else {
				p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
				p.keys("edit\r")
				p.see("task.finished: completed")
				p.keys("/undo\r") // No implicit TUI restoration/authority path.
				p.see("Unknown local command")
				p.keys("\x04")
				p.restored(0)
				entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
				if err != nil || len(entries) != 1 {
					t.Fatalf("sessions: %v %v", entries, err)
				}
				id = entries[0].Name()
			}
			cp := checkpointList(t, c, id)
			if len(cp) != 1 {
				t.Fatalf("checkpoints: %v", cp)
			}
			c.file("work.txt", "USER SENTINEL\n")
			_, before := c.session(id)
			cmd := c.cmd("", "undo", "--checkpoint", cp[0]["id"].(string))
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "stale") {
				t.Fatalf("auto-write overrode restore conflict: %v %s", err, out)
			}
			c.content("work.txt", "USER SENTINEL\n")
			if _, after := c.session(id); after != before {
				t.Fatal("stale restore appended intent/effect")
			}
			c.file("work.txt", "after\n")
			if out, err := c.cmd("", "undo", "--checkpoint", cp[0]["id"].(string)).CombinedOutput(); err != nil {
				t.Fatalf("explicit matching restore: %v %s", err, out)
			}
			c.content("work.txt", "before\n")
			if worktreeGit(t, workspace, "rev-parse", "HEAD") != head || !bytes.Equal(worktreeContents(t, indexPath), index) {
				t.Fatal("restore changed HEAD/index")
			}
		})
	}
}
