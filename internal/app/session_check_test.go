package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

// This local subprocess holds an OS lock while running, so the caller can
// distinguish cancellation of active work from cancellation before dispatch.
func TestSessionCheckProcess(t *testing.T) {
	if len(os.Args) != 4 || os.Args[1] != "-test.run=^TestSessionCheckProcess$" || os.Args[2] != "--" || os.Args[3] != "hold" {
		return
	}
	lock, err := os.OpenFile("check.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		os.Exit(90)
	}
	if os.WriteFile("check.ready", nil, 0600) != nil {
		os.Exit(91)
	}
	time.Sleep(8 * time.Second) // Hard stop if a regression loses caller cancellation.
	os.Exit(92)
}

func TestSessionAPICancelsActiveCheckWithoutTerminal(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	argv, _ := json.Marshal([]string{executable, "-test.run=^TestSessionCheckProcess$", "--", "hold"})
	cfg := app.Config{Dependencies: sessionruntime.Dependencies(), Workspace: workspace, WorkflowMode: "direct", Model: "gpt-4.1-mini", OpenAIKey: "sk-scripted-no-network", ProjectCheck: string(argv), Transport: scriptedModel(func(*http.Request) (*http.Response, error) {
		return response(completed(`[{"type":"function_call","id":"fc_check","call_id":"check","name":"run_project_check","arguments":"{}","status":"completed"}]`)), nil
	})}
	s, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type result struct {
		out   agent.Outcome
		check *agent.CheckResult
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var check *agent.CheckResult
		_, out, err := s.Turn(ctx, "Run the configured check", func(context.Context, string) agent.Decision { return agent.Approved }, func(e app.TurnEvent) error {
			if e.ToolResult != nil {
				check = e.ToolResult.Check
			}
			return nil
		})
		done <- result{out, check, err}
	}()
	deadline := time.After(3 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(filepath.Join(workspace, "check.ready")); err == nil {
			break
		}
		select {
		case got := <-done:
			t.Fatalf("turn ended before check became active: %+v", got)
		case <-deadline:
			cancel()
			<-done
			t.Fatal("check never became active")
		case <-tick.C:
		}
	}
	cancel()
	select {
	case got := <-done:
		if got.err != nil || got.out.Status != "stopped" || got.check == nil || got.check.Status != "cancelled" {
			t.Fatalf("active check cancellation: %+v, check=%+v", got, got.check)
		}
	case <-time.After(2 * time.Second):
		<-done
		t.Fatal("turn did not stop promptly after cancellation")
	}
	// The actual process has released its lock, not merely lost its observer.
	lock, err := os.OpenFile(filepath.Join(workspace, "check.lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("check process is still active: %v", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	cfg.Resume, cfg.SessionID = true, s.ID()
	s.Close()
	resumed, err := app.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	unknown, err := resumed.UnknownOutcomes()
	if err != nil || len(unknown) != 0 {
		t.Fatalf("cancelled check was not recorded as a known outcome: %+v %v", unknown, err)
	}
}
