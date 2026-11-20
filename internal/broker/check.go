package broker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

const (
	checkTool        = "run_project_check"
	checkTime        = 10 * time.Second
	checkDrainTime   = time.Second
	checkOutputLimit = 8192
)

type projectCheck struct {
	argv   []string
	review string
}

func parseCheck(workspace, config string, secrets []string) (projectCheck, error) {
	if config == "" {
		return projectCheck{}, nil
	}
	invalid := errors.New("THRAS_PROJECT_CHECK must be a bounded JSON array of strings with an absolute executable path first")
	var fields []*string
	if len(config) > reviewLimit || !utf8.ValidString(config) || json.Unmarshal([]byte(config), &fields) != nil || len(fields) == 0 {
		return projectCheck{}, invalid
	}
	argv, quoted := make([]string, 0, len(fields)), make([]string, 0, len(fields))
	for _, arg := range fields {
		if arg == nil || strings.ContainsAny(*arg, "\x00\ufffd") || textsafe.ContainsSecret(*arg, secrets...) {
			return projectCheck{}, invalid
		}
		argv = append(argv, *arg)
		quoted = append(quoted, strconv.QuoteToASCII(*arg))
	}
	if !filepath.IsAbs(argv[0]) {
		return projectCheck{}, invalid
	}
	review := fmt.Sprintf("\nRun project check in workspace %s\nargv: [%s]",
		strconv.QuoteToASCII(workspace), strings.Join(quoted, ", "))
	if len(review) > reviewLimit {
		return projectCheck{}, invalid
	}
	return projectCheck{argv: argv, review: review}, nil
}

// ProtectSecrets extends workspace redaction after a credential rotates. A
// configured check may not expose a newly learned credential in its argv.
func (b *Workspace) ProtectSecrets(secrets ...string) error {
	for _, arg := range b.check.argv {
		if textsafe.ContainsSecret(arg, secrets...) {
			return errors.New("THRAS_PROJECT_CHECK contains private credential data")
		}
	}
	for _, secret := range secrets {
		if secret != "" && !slices.Contains(b.secrets, secret) {
			b.secrets = append(b.secrets, secret)
		}
	}
	return nil
}

// CheckDigest binds resume to the same validated argv, independent of JSON whitespace.
// It does not attest to the executable or project file contents.
func (b *Workspace) CheckDigest() string {
	if len(b.check.argv) == 0 {
		return ""
	}
	argv, _ := json.Marshal(b.check.argv)
	return fmt.Sprintf("%x", sha256.Sum256(argv))
}

func checkDefinition() agent.Tool {
	return agent.Tool{
		Name: checkTool, Description: "Request the developer-configured project check. The developer must approve each invocation. Takes no arguments.",
		Schema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
	}
}

func (b *Workspace) prepareCheck(args string) (action, agent.ToolResult) {
	if _, err := stringArgs(args); err != nil {
		return action{}, agent.ToolResult{Error: "invalid run_project_check arguments: expected an empty object"}
	}
	if b.check.review == "" {
		return action{}, agent.ToolResult{Error: "no developer project check configured"}
	}
	return action{
		title:   "Run project check",
		review:  b.check.review,
		warning: "This runs with the developer's privileges and is not OS-sandboxed. Approve only in a trusted disposable workspace.",
		run:     b.runCheck,
	}, agent.ToolResult{}
}

func (b *Workspace) runCheck(turn context.Context, start func() error) (agent.ToolResult, error) {
	const stale = "project check not started: the reviewed workspace moved or changed identity"
	if turn.Err() != nil {
		return agent.ToolResult{Error: "turn stopped before project check started"}, nil
	}
	if !b.workspaceStillSelected() {
		return agent.ToolResult{Error: stale}, nil
	}
	if err := start(); err != nil {
		return agent.ToolResult{}, err
	}
	if !b.workspaceStillSelected() {
		return agent.ToolResult{Error: stale}, nil
	}

	ctx, cancel := context.WithTimeout(turn, checkTime)
	defer cancel()
	cmd := exec.Command(b.check.argv[0], b.check.argv[1:]...)
	cmd.Dir = b.workspace.Name()
	cmd.Env = []string{} // non-nil: inherit nothing (including PWD and provider credentials)
	// The child reads /dev/null and has its own session/process group. Never
	// signal the CLI's group or rely on WaitDelay for group cancellation.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = checkDrainTime
	var captured checkOutput
	cmd.Stdout, cmd.Stderr = &captured, &captured

	if ctx.Err() != nil {
		return agent.ToolResult{Error: "turn stopped before project check started"}, nil
	}
	if err := cmd.Start(); err != nil {
		return agent.ToolResult{Check: &agent.CheckResult{Status: "start_failed"}, Error: "could not start the configured project check; verify the executable and workspace"}, nil
	}
	// CommandContext stops watching when the launcher exits, before Wait
	// drains pipes that an ordinary same-group worker may still hold open.
	drained, watcherDone := make(chan struct{}), make(chan struct{})
	var interrupted, signalErr error
	go func() {
		defer close(watcherDone)
		select {
		case <-drained:
			return
		case <-ctx.Done():
		}
		select {
		case <-drained:
			return
		default:
		}
		interrupted = ctx.Err()
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != syscall.ESRCH {
			signalErr = err
		}
	}()
	err := cmd.Wait()
	close(drained)
	<-watcherDone
	observed := &agent.CheckResult{Status: "passed"}
	if state := cmd.ProcessState; state != nil {
		if code := state.ExitCode(); code >= 0 {
			observed.ExitCode = &code
		}
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			observed.Signal = status.Signal().String()
		}
	}
	content, truncated := captured.result(b.secrets)
	result := agent.ToolResult{Check: observed, Content: content, Truncated: truncated}
	switch {
	case errors.Is(interrupted, context.DeadlineExceeded):
		observed.Status = "timed_out"
		result.Error = "project check timed out; effects were not rolled back"
	case errors.Is(interrupted, context.Canceled):
		observed.Status = "cancelled"
		result.Error = "project check cancelled; effects were not rolled back"
	case errors.Is(err, exec.ErrWaitDelay):
		observed.Status = "output_drain_failed"
		result.Error = "project check exited but its output pipes did not close in time"
		result.Truncated = true
	case err != nil:
		observed.Status = "failed"
		result.Error = "project check did not pass"
	}
	if signalErr != nil {
		result.Error += "; could not signal the process group"
	}
	return result, nil
}

// Retain one fixed budget across stdout and stderr, but continue draining so a
// verbose child does not block on a full pipe. os/exec serializes writes to the
// same writer; no ordering between concurrent writers in the child is assumed.
type checkOutput struct {
	data      bytes.Buffer
	truncated bool
}

func (w *checkOutput) Write(p []byte) (int, error) {
	n := min(len(p), checkOutputLimit-w.data.Len())
	_, _ = w.data.Write(p[:n])
	w.truncated = w.truncated || n < len(p)
	return len(p), nil
}

func (w *checkOutput) result(secrets []string) (string, bool) {
	content := strings.ToValidUTF8(textsafe.Redact(w.data.String(), secrets...), "\ufffd")
	content, capped := textsafe.CapUTF8(content, checkOutputLimit)
	return content, w.truncated || capped
}
