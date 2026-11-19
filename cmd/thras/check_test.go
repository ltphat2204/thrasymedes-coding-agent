package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
	for _, want := range []string{strconv.QuoteToASCII(argv[0]), strconv.QuoteToASCII(literal), strconv.QuoteToASCII(workspace), "developer's privileges", "not OS-sandboxed", "trusted disposable workspace"} {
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
		if event["type"] == "tool.completed" {
			assertResult(event["data"].(obj)["result"].(obj))
		}
	}
	c.content("check.marker", literal)
	if _, err := os.Stat(filepath.Join(c.workspace, "not-an-argument")); !os.IsNotExist(err) {
		t.Fatalf("argument was evaluated as shell code: %v", err)
	}
}
