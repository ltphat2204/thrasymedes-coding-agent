//go:build darwin && cgo

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoWriteKeepsNestedCodeModeApprovalInBothPresentations(t *testing.T) {
	for _, presentation := range []string{"cli", "tui"} {
		t.Run(presentation, func(t *testing.T) {
			c := newCLI(t)
			c.file("work.txt", "before\n")
			server := toolServer(t, "code", []obj{scriptCall("script", obj{"source": `const result = tools.edit({path:"work.txt",content:"must not apply\n"}); return result.error;`})}, func(results obj) {
				result := results["script"].(obj)
				receipt := result["code"].(obj)
				if result["content"] != "action denied" || receipt["completed_edits"] != nil || receipt["status"] != "completed" {
					t.Errorf("nested auto-write bypass: %v", result)
				}
			})
			if presentation == "cli" {
				terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--workflow", "direct", "--auto-write", "--output", "jsonl", "nested edit"))
				if shown := review(); !strings.Contains(shown, `"must not apply\n"`) {
					t.Fatalf("wrong nested review: %s", shown)
				}
				c.content("work.txt", "before\n")
				_, _ = terminal.WriteString("no\n")
				wait(0)
			} else {
				p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { cmd.Args = append(cmd.Args, "--auto-write") })
				p.keys("nested edit\r")
				p.see("Review pending: nested-1")
				p.keys("\x12")
				p.seeFlow(`+ "must not apply\n"`)
				c.content("work.txt", "before\n")
				p.keys("n")
				p.see("task.finished: completed")
				p.keys("\x04")
				p.restored(0)
			}
			c.content("work.txt", "before\n")
			entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
			if err != nil || len(entries) != 1 {
				t.Fatalf("sessions: %v %v", entries, err)
			}
			history, raw := c.session(entries[0].Name())
			var decisions int
			for _, e := range history {
				if e["type"] == "edit.authorized" || e["type"] == "code.edit.authorized" || e["type"] == "code.tool.started" {
					t.Fatalf("nested edit authorized/started: %s", raw)
				}
				if e["type"] == "code.approval.decided" && e["data"].(obj)["decision"] == "denied" {
					decisions++
				}
			}
			if decisions != 1 || len(checkpointList(t, c, entries[0].Name())) != 0 {
				t.Fatalf("nested denial evidence missing: %s", raw)
			}
		})
	}
}
