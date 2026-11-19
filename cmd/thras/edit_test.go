package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

const approvalPrompt = "Type yes to approve this action, or no to deny: "

func editCall(id, path, content string) obj {
	args, _ := json.Marshal(obj{"path": path, "content": content})
	return toolCall(id, "edit_file", string(args))
}

func editServer(t *testing.T, calls []obj, result func(obj)) *httptest.Server {
	t.Helper()
	return toolServer(t, "edit_file", calls, result)
}

func toolServer(t *testing.T, name string, calls []obj, result func(obj)) *httptest.Server {
	t.Helper()
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if !strings.Contains(body, `"name":"`+name+`"`) {
			t.Errorf("the CLI did not advertise %s", name)
		}
		if rounds.Add(1) == 1 {
			complete(w, calls, nil)
			return
		}
		if result == nil {
			t.Error("the blocked request continued to the model")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		result(toolResults(t, body))
		answer(w, "Tool outcome received.", nil)
	}))
	t.Cleanup(server.Close)
	return server
}

func toolResults(t *testing.T, body string) obj {
	t.Helper()
	var req struct {
		Input []struct {
			Type, Output string
			ID           string `json:"call_id"`
		}
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Error(err)
	}
	results := obj{}
	for _, item := range req.Input {
		if item.Type == "function_call_output" {
			var toolResult obj
			if err := json.Unmarshal([]byte(item.Output), &toolResult); err != nil {
				t.Error(err)
			}
			results[item.ID] = toolResult
		}
	}
	return results
}

func (c cliFixture) content(path, want string) {
	c.t.Helper()
	got, err := os.ReadFile(filepath.Join(c.workspace, path))
	if err != nil || string(got) != want {
		c.t.Fatalf("%s: got %q (%v), want %q", path, got, err, want)
	}
}

func openTestTTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	return master, slave
}

func startTTYRun(t *testing.T, cmd *exec.Cmd) (*os.File, func() string, func(int) []obj) {
	t.Helper()
	terminal, review, wait := startTTYCommand(t, cmd)
	return terminal, review, func(code int) []obj {
		t.Helper()
		return records(t, wait(code))
	}
}

func startTTYCommand(t *testing.T, cmd *exec.Cmd) (*os.File, func() string, func(int) string) {
	t.Helper()
	master, slave := openTestTTY(t)
	cmd.Stdin, cmd.Stderr = slave, slave
	var stdout strings.Builder
	cmd.Stdout = &stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = slave.Close()
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	reader := bufio.NewReader(master)
	review := func() string {
		t.Helper()
		done := make(chan string, 1)
		go func() {
			var read strings.Builder
			for read.Len() < 32768 && !strings.HasSuffix(read.String(), approvalPrompt) {
				b, err := reader.ReadByte()
				if err != nil {
					break
				}
				read.WriteByte(b)
			}
			done <- read.String()
		}()
		select {
		case got := <-done:
			if !strings.HasSuffix(got, approvalPrompt) {
				t.Fatalf("terminal closed without review: %q", got)
			}
			return got
		case <-time.After(5 * time.Second):
			t.Fatal("no terminal review prompt")
			return ""
		}
	}
	wait := func(code int) string {
		t.Helper()
		waitExit(t, cmd, code, &stdout)
		return stdout.String()
	}
	return master, review, wait
}

func waitExit(t *testing.T, cmd *exec.Cmd, code int, stdout *strings.Builder) {
	t.Helper()
	err := cmd.Wait()
	var exit *exec.ExitError
	if code == 0 && err != nil || code != 0 && (!errors.As(err, &exit) || exit.ExitCode() != code) {
		t.Fatalf("expected exit %d, got %v: %s", code, err, stdout.String())
	}
}

func toolHistory(t *testing.T, c cliFixture, events []obj, outcome string, steps ...string) []obj {
	t.Helper()
	final := events[len(events)-1]
	if final["type"] != "task.finished" || final["data"].(obj)["status"] != outcome {
		t.Fatalf("unexpected task outcome: %v", events)
	}
	history, raw := c.session(final["session_id"].(string))
	var relevant []obj
	for _, event := range history {
		kind := event["type"].(string)
		if strings.HasPrefix(kind, "approval.") || strings.HasPrefix(kind, "tool.") {
			relevant = append(relevant, event)
		}
	}
	if !slices.Equal(eventTypes(relevant), steps) {
		t.Fatalf("unexpected tool history: %s", raw)
	}
	return relevant
}

func TestRunAppliesOnlyTheReviewedEditAndContinues(t *testing.T) {
	c := newCLI(t)
	c.file("src/hello.txt", "one \t\n")
	c.file("untouched.txt", "unrelated")
	path := filepath.Join(c.workspace, "src/hello.txt")
	if err := os.Chmod(path, 0751); err != nil {
		t.Fatal(err)
	}
	server := editServer(t, []obj{editCall("edit", "src/hello.txt", "two\n\x1b")}, func(results obj) {
		if result, ok := results["edit"].(obj); !ok || result["error"] != nil || result["content"] == nil {
			t.Errorf("the approved edit did not return success to the model: %v", results)
		}
	})
	terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Edit hello.txt"))
	shown := review()
	for _, want := range []string{`"src/hello.txt"`, `"one \t\n"`, `"two\n\x1b"`} {
		if !strings.Contains(shown, want) || strings.ContainsRune(shown, '\x1b') {
			t.Fatalf("review did not show exact escaped bytes: %q", shown)
		}
	}
	c.content("src/hello.txt", "one \t\n")
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	for i := 1; i < len(history); i++ {
		if history[i]["parent"] != history[i-1]["id"] {
			t.Fatalf("edit records are not correlated: %v", history)
		}
	}
	if history[1]["data"].(obj)["decision"] != "approved" {
		t.Fatalf("approval not recorded: %v", history[1])
	}
	c.content("src/hello.txt", "two\n\x1b")
	c.content("untouched.txt", "unrelated")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0751 {
		t.Fatalf("basic file permissions not preserved: %v (%v)", info, err)
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatalf("unexpected edit artifacts: %v (%v)", files, err)
	}
}

func TestRunDeniedEditDoesNotAuthorizeTheNextProposal(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "before")
	server := editServer(t, []obj{editCall("first", "file.txt", "first"), editCall("second", "file.txt", "second")}, func(results obj) {
		for _, id := range []string{"first", "second"} {
			if result, ok := results[id].(obj); !ok || result["error"] != "action denied" {
				t.Errorf("expected denial for %s: %v", id, results)
			}
		}
	})
	terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Edit file.txt"))
	review()
	if _, err := terminal.WriteString("no\nyes\n"); err != nil {
		t.Fatal(err)
	}
	review()
	if _, err := terminal.WriteString("yes please\n"); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.completed", "approval.requested", "approval.decided", "tool.completed")
	for _, i := range []int{1, 4} {
		if history[i]["data"].(obj)["decision"] != "denied" {
			t.Fatalf("expected denial: %v", history)
		}
	}
	c.content("file.txt", "before")
}

func TestRunBlocksEditsWithoutUsableInteractiveApproval(t *testing.T) {
	for _, scenario := range []string{"piped yes", "different terminals", "no terminal prompt channel", "explicit non-interactive", "terminal EOF"} {
		t.Run(scenario, func(t *testing.T) {
			c := newCLI(t)
			c.file("file.txt", "before")
			server := editServer(t, []obj{editCall("edit", "file.txt", "after")}, nil)
			args := []string{"run", "--output", "jsonl"}
			if scenario == "explicit non-interactive" {
				args = append(args, "--non-interactive")
			}
			cmd := c.cmd(server.URL, append(args, "Edit file.txt")...)
			var events []obj
			if scenario == "terminal EOF" {
				terminal, review, wait := startTTYRun(t, cmd)
				review()
				if _, err := terminal.WriteString("\x04"); err != nil {
					t.Fatal(err)
				}
				events = wait(3)
			} else {
				master, slave := openTestTTY(t)
				cmd.Stdin, cmd.Stderr = slave, slave
				switch scenario {
				case "piped yes":
					cmd.Stdin = strings.NewReader("yes\n")
				case "different terminals":
					_, cmd.Stdin = openTestTTY(t)
				case "no terminal prompt channel":
					cmd.Stderr = new(bytes.Buffer)
				}
				if _, err := master.WriteString("yes\n"); err != nil {
					t.Fatal(err)
				}
				// No review may be printed even if the CLI has a terminal for diagnostics.
				stdout, err := cmd.Output()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 3 {
					t.Fatalf("expected exit 3: %v (%s)", err, stdout)
				}
				events = records(t, string(stdout))
			}
			history := toolHistory(t, c, events, "approval_required", "approval.requested", "approval.decided", "tool.completed")
			if history[1]["data"].(obj)["decision"] != "unavailable" {
				t.Fatalf("expected unavailable approval: %v", history)
			}
			c.content("file.txt", "before")
		})
	}
}

func TestRunChecksEditAgainAfterApproval(t *testing.T) {
	for _, scenario := range []string{"same-size new contents", "identical bytes at new inode", "changed permissions", "replaced parent"} {
		t.Run(scenario, func(t *testing.T) {
			c := newCLI(t)
			c.file("dir/file.txt", "before")
			server := editServer(t, []obj{editCall("edit", "dir/file.txt", "after")}, func(results obj) {
				result, _ := results["edit"].(obj)
				message, _ := result["error"].(string)
				if !strings.Contains(message, "stale") {
					t.Errorf("expected stale edit result: %v", results)
				}
			})
			terminal, review, wait := startTTYRun(t, c.cmd(server.URL, "run", "--output", "jsonl", "Edit file.txt"))
			review()
			path := filepath.Join(c.workspace, "dir/file.txt")
			want := "before"
			switch scenario {
			case "same-size new contents":
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				want = "nearby"
				c.file("dir/file.txt", want)
				if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "identical bytes at new inode":
				c.file("dir/replacement.txt", want)
				if err := os.Rename(filepath.Join(c.workspace, "dir/replacement.txt"), path); err != nil {
					t.Fatal(err)
				}
			case "changed permissions":
				if err := os.Chmod(path, 0644); err != nil {
					t.Fatal(err)
				}
			case "replaced parent":
				if err := os.Rename(filepath.Dir(path), filepath.Join(c.workspace, "moved")); err != nil {
					t.Fatal(err)
				}
				c.file("dir/file.txt", want)
			}
			if _, err := terminal.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			history := toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.completed")
			if history[1]["data"].(obj)["decision"] != "approved" {
				t.Fatalf("approved stale edit not recorded: %v", history)
			}
			c.content("dir/file.txt", want)
		})
	}
}

func TestRunInterruptWhileAwaitingEditApproval(t *testing.T) {
	c := newCLI(t)
	c.file("file.txt", "before")
	server := editServer(t, []obj{editCall("edit", "file.txt", "after")}, nil)
	cmd := c.cmd(server.URL, "run", "--output", "jsonl", "Edit file.txt")
	_, review, wait := startTTYRun(t, cmd)
	review()
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(130), "stopped", "approval.requested", "approval.decided", "tool.completed")
	if history[1]["data"].(obj)["decision"] != "cancelled" {
		t.Fatalf("cancellation was not recorded: %v", history)
	}
	c.content("file.txt", "before")
}

func TestRunRejectsUnsafeOrUnreviewableEditTargetsBeforeApproval(t *testing.T) {
	c := newCLI(t)
	outside := filepath.Join(c.home, "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"dir/file.txt": "original", " ambiguous.txt": "leading space", "invisible\u200b.txt": "invisible",
		".git/config": "metadata", "nested/.git": "gitdir: ../separate\n", "nested/file.txt": "linked checkout",
		"separate/HEAD": "ref: refs/heads/main\n", "separate/refs/heads/main": "metadata", "separate/objects/keep": "metadata",
		"large.txt": strings.Repeat("a", 8193), "expanded.txt": strings.Repeat("\x1b", 8192),
	} {
		c.file(path, content)
	}
	for link, target := range map[string]string{"escape": outside, "alias": "dir", "git-alias": ".git", "leaf": "dir/file.txt"} {
		if err := os.Symlink(target, filepath.Join(c.workspace, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(c.workspace, ".git/config"), filepath.Join(c.workspace, "hardlink")); err != nil {
		t.Fatal(err)
	}
	paths := []string{outside, "../outside.txt", "dir/./file.txt", "dir//file.txt", " ambiguous.txt", "invisible\u200b.txt", "escape",
		"alias/file.txt", "leaf", "git-alias/config", ".GiT/config", "hardlink", "nested/file.txt", "separate/HEAD", "missing.txt", "large.txt", "expanded.txt"}
	calls := make([]obj, 0, len(paths))
	for i, path := range paths {
		calls = append(calls, editCall(fmt.Sprintf("call-%d", i), path, "new"))
	}
	// Stay within the turn's tool budget; each batch is a separate invocation.
	for offset := 0; offset < len(calls); offset += 10 {
		end := min(offset+10, len(calls))
		server := editServer(t, calls[offset:end], func(results obj) {
			for i := offset; i < end; i++ {
				if result, ok := results[fmt.Sprintf("call-%d", i)].(obj); !ok || result["error"] == nil {
					t.Errorf("unsafe edit was not rejected for %q: %v", paths[i], result)
				}
			}
		})
		cmd := c.cmd(server.URL, "run", "--output", "jsonl", "Attempt unsafe paths")
		stdout, err := cmd.Output()
		if err != nil {
			t.Fatalf("refusals should return to the model: %v\n%s", err, stdout)
		}
		refusals := slices.Repeat([]string{"tool.completed"}, end-offset)
		toolHistory(t, c, records(t, string(stdout)), "completed", refusals...)
	}
	c.content("dir/file.txt", "original")
	c.content(" ambiguous.txt", "leading space")
	c.content(".git/config", "metadata")
	c.content("nested/file.txt", "linked checkout")
	c.content("separate/HEAD", "ref: refs/heads/main\n")
	c.content("large.txt", strings.Repeat("a", 8193))
	c.content("expanded.txt", strings.Repeat("\x1b", 8192))
	if data, err := os.ReadFile(outside); err != nil || string(data) != "outside" {
		t.Fatalf("outside file changed: %q (%v)", data, err)
	}
}
