package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The project check is a real local process. It runs only when the configured
// argv selects this entry point, not when the test suite runs normally.
func TestProjectCheckProcess(t *testing.T) {
	if len(os.Args) < 4 || os.Args[1] != "-test.run=^TestProjectCheckProcess$" || os.Args[2] != "--" {
		return
	}
	if len(os.Environ()) != 0 {
		_, _ = os.Stderr.WriteString("unexpected inherited environment\n")
		os.Exit(91)
	}
	if data, err := io.ReadAll(os.Stdin); err != nil || len(data) != 0 {
		os.Exit(94)
	}
	switch os.Args[3] {
	case "fail":
		_, _ = os.Stderr.WriteString("assertion failed\n")
		os.Exit(7)
	case "verbose":
		_, _ = os.Stdout.WriteString("check output\n\x1b[31m" + testKey + "\n" + strings.Repeat("x", 1<<20) + "must be dropped")
		os.Exit(0)
	case "launcher_exits":
		launcher, err := os.OpenFile("launcher.lock", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil || syscall.Flock(int(launcher.Fd()), syscall.LOCK_EX) != nil {
			os.Exit(96)
		}
		cmd := exec.Command(os.Args[0], projectCheckArgv("child")[1:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			os.Exit(95)
		}
		os.Exit(0) // The ordinary same-group child still holds the output pipe.
	case "hold":
		if err := os.WriteFile("check.marker", []byte("effect before cancellation"), 0600); err != nil {
			os.Exit(93)
		}
		cmd := exec.Command(os.Args[0], projectCheckArgv("child")[1:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			os.Exit(95)
		}
		os.Exit(0)
	case "child":
		lock, err := os.OpenFile("child.lock", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil ||
			os.WriteFile("child.ready", nil, 0600) != nil {
			os.Exit(96)
		}
		time.Sleep(14 * time.Second) // Hard stop even if the test fails to cancel us.
		_ = lock.Close()
		os.Exit(0)
	}
	if os.Args[3] != "pass" || len(os.Args) != 5 {
		os.Exit(92)
	}
	if err := os.WriteFile("check.marker", []byte(os.Args[4]), 0600); err != nil {
		os.Exit(93)
	}
	_, _ = os.Stdout.WriteString("check stdout\n")
	_, _ = os.Stderr.WriteString("check stderr\n")
	os.Exit(0)
}

func requestCheck(id string) obj { return toolCall(id, "run_project_check", `{}`) }

func configuredCheck(cmd *exec.Cmd, argv ...string) *exec.Cmd {
	config, _ := json.Marshal(argv)
	cmd.Env = append(cmd.Env, "THRAS_PROJECT_CHECK="+string(config), "PRIVATE_TEST_VARIABLE=must-not-be-inherited")
	return cmd
}

func projectCheckArgv(args ...string) []string {
	return append([]string{os.Args[0], "-test.run=^TestProjectCheckProcess$", "--"}, args...)
}

func TestRunShowsAndRecordsTheApprovedCheck(t *testing.T) {
	c := newCLI(t)
	const literal = "a b; $(touch not-an-argument)\t"
	argv := projectCheckArgv("pass", literal)
	assertResult := func(result obj) {
		t.Helper()
		check, _ := result["check"].(obj)
		content, _ := result["content"].(string)
		if check["status"] != "passed" || check["exit_code"] != float64(0) || result["error"] != nil ||
			!strings.Contains(content, "check stdout\n") || !strings.Contains(content, "check stderr\n") {
			t.Errorf("expected passing check with output: %v", result)
		}
	}
	server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, func(results obj) {
		result, _ := results["check"].(obj)
		assertResult(result)
	})
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run the project check"), argv...)
	terminal, review, wait := startTTYRun(t, cmd)
	shown := review()
	workspace, err := filepath.EvalSymlinks(c.workspace)
	if err != nil {
		t.Fatal(err)
	}
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = strconv.QuoteToASCII(arg)
	}
	for _, want := range []string{"argv: [" + strings.Join(quoted, ", ") + "]", strconv.QuoteToASCII(workspace), "developer's privileges", "not OS-sandboxed", "trusted disposable workspace"} {
		if !strings.Contains(shown, want) {
			t.Fatalf("review did not show %q: %q", want, shown)
		}
	}
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
		t.Fatalf("check ran before approval: %v", err)
	}
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	events := wait(0)
	history := toolHistory(t, c, events, "completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	if history[1]["data"].(obj)["decision"] != "approved" {
		t.Fatalf("missing approval: %v", history)
	}
	assertResult(history[3]["data"].(obj)["result"].(obj))
	for _, event := range events {
		switch event["type"] {
		case "tool.completed":
			assertResult(event["data"].(obj)["result"].(obj))
		case "approval.requested":
			data := event["data"].(obj)
			if data["title"] != "Run project check" || data["tool"] != "run_project_check" || data["call_id"] != "check" ||
				len(data) != 3 || history[0]["data"].(obj)["review"] != nil {
				t.Fatalf("approval event did not contain metadata only: %v", data)
			}
		case "approval.decided":
			if event["parent"] != history[0]["id"] {
				t.Fatalf("decision did not reference the approval request: %v", event)
			}
		}
	}
	c.content("check.marker", literal)
	id := events[len(events)-1]["session_id"].(string)
	if diff := expectExit(t, c.cmd("", "diff", "--session", id), 0); len(diff) != 0 {
		t.Fatalf("project check side effects were attributed: %s", diff)
	}
	if _, err := os.Stat(filepath.Join(c.workspace, "not-an-argument")); !os.IsNotExist(err) {
		t.Fatalf("argument was evaluated as shell code: %v", err)
	}
}

func TestRunDoesNotStartChecksWithoutApproval(t *testing.T) {
	for _, scenario := range []string{"denied", "piped yes", "non-interactive"} {
		t.Run(scenario, func(t *testing.T) {
			c := newCLI(t)
			args := []string{"run", "--output", "jsonl"}
			if scenario == "non-interactive" {
				args = append(args, "--non-interactive")
			}
			var continuation func(obj)
			if scenario == "denied" {
				continuation = func(results obj) {
					result, _ := results["check"].(obj)
					if result["error"] != "action denied" {
						t.Errorf("missing denial in continuation: %v", results)
					}
				}
			}
			server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, continuation)
			cmd := configuredCheck(c.cmd(server.URL, append(args, "Run check")...), projectCheckArgv("pass", "must not run")...)
			var events []obj
			status, decision := "approval_required", "unavailable"
			if scenario == "denied" {
				status, decision = "completed", "denied"
				terminal, review, wait := startTTYRun(t, cmd)
				review()
				if _, err := terminal.WriteString("no\n"); err != nil {
					t.Fatal(err)
				}
				events = wait(0)
			} else {
				master, slave := openTestTTY(t)
				cmd.Stdin, cmd.Stderr = slave, slave
				if scenario == "piped yes" {
					cmd.Stdin = strings.NewReader("yes\n")
				} else if _, err := master.WriteString("yes\n"); err != nil {
					t.Fatal(err)
				}
				stdout, err := cmd.Output()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 3 {
					t.Fatalf("expected exit 3, got %v: %s", err, stdout)
				}
				events = records(t, string(stdout))
			}
			history := toolHistory(t, c, events, status, "approval.requested", "approval.decided", "tool.completed")
			if history[1]["data"].(obj)["decision"] != decision {
				t.Fatalf("expected %s: %v", decision, history)
			}
			if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
				t.Fatalf("unapproved check started: %v", err)
			}
		})
	}
}

func TestRunRejectsModelOverridesAndDistinguishesCheckFailures(t *testing.T) {
	for _, status := range []string{"failed", "start_failed"} {
		t.Run(status, func(t *testing.T) {
			c := newCLI(t)
			argv := projectCheckArgv("fail")
			if status == "start_failed" {
				argv = []string{filepath.Join(c.workspace, "not-an-executable")}
			}
			calls := []obj{
				toolCall("override", "run_project_check", `{"command":"/bin/echo","args":["surprise"],"cwd":"/","env":{"PRIVATE":"secret"}}`),
				requestCheck("check"),
			}
			assertResult := func(result obj) {
				t.Helper()
				check, _ := result["check"].(obj)
				if check["status"] != status || result["error"] == nil ||
					(status == "failed" && (check["exit_code"] != float64(7) || result["content"] != "assertion failed\n")) ||
					(status == "start_failed" && (check["exit_code"] != nil || result["content"] != nil)) {
					t.Errorf("unexpected check outcome: %v", result)
				}
			}
			server := toolServer(t, "run_project_check", calls, func(results obj) {
				override, _ := results["override"].(obj)
				if override["error"] != "invalid run_project_check arguments: expected an empty object" || override["check"] != nil {
					t.Errorf("override was not rejected: %v", results)
				}
				result, _ := results["check"].(obj)
				assertResult(result)
			})
			cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run check"), argv...)
			terminal, review, wait := startTTYRun(t, cmd)
			if shown := review(); !strings.Contains(shown, strconv.QuoteToASCII(argv[0])) || strings.Contains(shown, "surprise") {
				t.Fatalf("wrong executable in review: %q", shown)
			}
			if _, err := terminal.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			history := toolHistory(t, c, wait(0), "completed", "tool.completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
			assertResult(history[4]["data"].(obj)["result"].(obj))
		})
	}
}

func TestRunRejectsACheckIfTheReviewedWorkspaceIsReplaced(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, func(results obj) {
		result, _ := results["check"].(obj)
		message, _ := result["error"].(string)
		if !strings.Contains(message, "reviewed workspace moved or changed identity") {
			t.Errorf("missing refusal for replaced workspace: %v", results)
		}
	})
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run check"), projectCheckArgv("pass", "must not run")...)
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	moved := filepath.Join(c.home, "moved-workspace")
	if err := os.Rename(c.workspace, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(c.workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.completed")
	for _, directory := range []string{c.workspace, moved} {
		if _, err := os.Stat(filepath.Join(directory, "check.marker")); !os.IsNotExist(err) {
			t.Fatalf("check ran in %s: %v", directory, err)
		}
	}
}

func TestRunDisplaysBoundedCheckOutputWithoutTerminalControls(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, func(results obj) {
		result, _ := results["check"].(obj)
		content, _ := result["content"].(string)
		if result["error"] != nil || result["truncated"] != true || len(content) > 8192 ||
			!strings.HasPrefix(content, "check output\n\x1b[31m[REDACTED]\n") || strings.Contains(content, "must be dropped") {
			t.Errorf("incorrect bounded check output (length %d)", len(content))
		}
	})
	cmd := configuredCheck(c.cmd(server.URL, "run", "Run verbose check"), projectCheckArgv("verbose")...)
	terminal, review, wait := startTTYCommand(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	shown := wait(0)
	if !strings.Contains(shown, "[project check: passed; exit code 0; output truncated]") || !strings.Contains(shown, `check output\n\x1b[31m[REDACTED]`) ||
		strings.ContainsAny(shown, "\x1b") || strings.Contains(shown, testKey) || strings.Contains(shown, "must be dropped") {
		t.Fatalf("missing safely rendered check outcome (length %d)", len(shown))
	}
}

func TestRunInterruptStopsCheckGroupWithoutUndoingEffectsOrDispatchingLaterCalls(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("active"), requestCheck("later")}, nil)
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run check"), projectCheckArgv("hold")...)
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	c.waitForCheckChild()
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(130), "stopped", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	checkStopped(t, history[3]["data"].(obj)["result"].(obj), "cancelled")
	c.assertCheckChildStopped()
}

func TestRunCancelsCheckGroupWhileDrainingAfterLauncherExit(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, nil)
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run check"), projectCheckArgv("launcher_exits")...)
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	c.waitForCheckChild()
	// The race runtime can delay the launcher's exit by one second.
	c.waitForUnlocked("launcher.lock", 3*time.Second)
	// Give Cmd.Wait time to observe the launcher exit, but interrupt within
	// the one-second output-drain window while the worker still holds the pipe.
	time.Sleep(100 * time.Millisecond)
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	history := toolHistory(t, c, wait(130), "stopped", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	result := history[3]["data"].(obj)["result"].(obj)
	check := result["check"].(obj)
	if check["status"] != "cancelled" || check["exit_code"] != float64(0) {
		t.Errorf("expected cancellation during drain with launcher already exited: %v", result)
	}
	c.waitForUnlocked("child.lock", time.Second)
}

func TestRunTimesOutCheckGroupAndReturnsTheOutcomeToTheModel(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("check")}, func(results obj) {
		result, _ := results["check"].(obj)
		checkStopped(t, result, "timed_out")
	})
	cmd := configuredCheck(c.cmd(server.URL, "run", "--output", "jsonl", "Run check"), projectCheckArgv("hold")...)
	terminal, review, wait := startTTYRun(t, cmd)
	review()
	if _, err := terminal.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	c.waitForCheckChild()
	history := toolHistory(t, c, wait(0), "completed", "approval.requested", "approval.decided", "tool.started", "tool.completed")
	checkStopped(t, history[3]["data"].(obj)["result"].(obj), "timed_out")
	c.assertCheckChildStopped()
}

func checkStopped(t *testing.T, result obj, status string) {
	t.Helper()
	check, _ := result["check"].(obj)
	message, _ := result["error"].(string)
	if check["status"] != status || check["signal"] != "killed" || !strings.Contains(message, "effects were not rolled back") {
		t.Errorf("expected observed %s without rollback: %v", status, result)
	}
}

func (c cliFixture) waitForCheckChild() {
	c.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(c.workspace, "child.ready")); err == nil {
			return
		}
	}
	c.t.Fatal("the check's child never became active")
}

func (c cliFixture) assertCheckChildStopped() {
	c.t.Helper()
	c.content("check.marker", "effect before cancellation")
	c.waitForUnlocked("child.lock", time.Second)
}

func (c cliFixture) waitForUnlocked(name string, timeout time.Duration) {
	c.t.Helper()
	lock, err := os.OpenFile(filepath.Join(c.workspace, name), os.O_RDWR, 0)
	if err != nil {
		c.t.Fatal(err)
	}
	defer lock.Close()
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return
		} else if !errors.Is(err, syscall.EWOULDBLOCK) {
			c.t.Fatal(err)
		}
	}
	c.t.Fatalf("check process still holds %s", name)
}
