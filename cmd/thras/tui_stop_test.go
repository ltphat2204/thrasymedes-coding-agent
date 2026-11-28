//go:build darwin || linux

package main

import (
	"errors"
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
)

func TestTUIStopCancelsActiveCheckAndStaysInSession(t *testing.T) {
	c := newCLI(t) // Plain directory: project checks remain prohibited in Git workspaces.
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		if requests.Add(1) == 1 {
			complete(w, []obj{requestCheck("active"), requestCheck("never")}, nil)
			return
		}
		answer(w, "fresh instruction completed", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { configuredCheck(cmd, tuiDrainCheckArgv("launch")...) })
	t.Cleanup(func() { releaseTUIDrain(t, c) })
	p.keys("\x13") // Stop at idle must not close the session or dispatch work.
	p.keys("run controlled check\r")
	p.see("Review pending: active")
	p.keys("\x12")
	p.seeFlow(`"launch"`)
	p.keys("y")
	c.waitForCheckChild()
	waitForTUIDrain(t, c)
	assertTUILockHeld(t, filepath.Join(c.workspace, "child.lock"))
	assertTUILockHeld(t, c.workspace)
	p.keys("saved draft\x13\x13") // Repeated Stop is idempotent; preserve the draft.
	p.see("stopping · waiting for terminal outcome")
	// The actual check group has exited, but an independently controlled pipe
	// holder keeps core cleanup in progress. Cancellation is not completion.
	c.assertCheckChildStopped()
	assertTUILockHeld(t, c.workspace)
	assertTUIStillStopping(t, c, p)
	releaseTUIDrain(t, c)
	p.see("task.finished: stopped")
	p.see("project check: cancelled")
	p.see("> saved draft")
	c.assertCheckChildStopped() // Actual process lock release, not just UI text.
	assertTUILockReleased(t, c.workspace)
	if requests.Load() != 1 {
		t.Fatalf("Stop automatically dispatched more work: %d requests", requests.Load())
	}
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("session identity: %v %v", entries, err)
	}
	id := entries[0].Name()
	history, raw := c.session(id)
	var starts []string
	for _, e := range history {
		if e["type"] == "tool.started" {
			starts = append(starts, e["data"].(obj)["id"].(string))
		}
		if e["type"] == "tool.completed" && e["data"].(obj)["call_id"] == "active" {
			checkStopped(t, e["data"].(obj)["result"].(obj), "cancelled")
		}
	}
	if !slices.Equal(starts, []string{"active"}) || !strings.Contains(raw, `"status":"cancelled"`) || !strings.Contains(raw, `"status":"stopped"`) {
		t.Fatalf("Stop lost durable cancellation or dispatched a later call: %s", raw)
	}
	// The workspace mutation lease is released, but this TUI still owns the
	// session journal. A competing controller must not take it over.
	busy := configuredCheck(c.cmd("", "resume", id), tuiDrainCheckArgv("launch")...)
	busy.Stdin = strings.NewReader("")
	if out, err := busy.CombinedOutput(); err == nil || !strings.Contains(string(out), "could not lock session log") {
		t.Fatalf("Stop surrendered the session: %v %s", err, out)
	}
	p.keys("\r") // Only a fresh explicit instruction may dispatch another turn.
	p.see("fresh instruction completed")
	p.see("task.finished: completed")
	if requests.Load() != 2 {
		t.Fatalf("fresh turn requests: %d", requests.Load())
	}
	p.keys("\x04")
	p.restored(0)
	entries, _ = os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if len(entries) != 1 || entries[0].Name() != id {
		t.Fatalf("Stop changed session identity: %v", entries)
	}
}

func TestTUIExitWaitsForCanceledCheckDrain(t *testing.T) {
	for _, exit := range []string{"Ctrl-D", "Ctrl-C", "SIGINT", "SIGTERM"} {
		t.Run(exit, func(t *testing.T) {
			c := newCLI(t)
			server := toolServer(t, "run_project_check", []obj{requestCheck("active"), requestCheck("never")}, nil)
			p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { configuredCheck(cmd, tuiDrainCheckArgv("launch")...) })
			t.Cleanup(func() { releaseTUIDrain(t, c) })
			p.keys("check\r")
			p.see("Review pending: active")
			p.keys("\x12")
			p.seeFlow(`"launch"`)
			p.keys("y")
			c.waitForCheckChild()
			waitForTUIDrain(t, c)
			switch exit {
			case "Ctrl-D":
				p.keys("\x04")
			case "Ctrl-C":
				p.keys("\x03")
			case "SIGINT":
				if err := p.cmd.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
			case "SIGTERM":
				if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			p.see("stopping · waiting for terminal outcome before exit")
			c.assertCheckChildStopped()
			assertTUILockHeld(t, c.workspace)
			assertTUIStillStopping(t, c, p)
			releaseTUIDrain(t, c)
			p.restored(0)
			assertTUILockReleased(t, c.workspace)
			entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
			if err != nil || len(entries) != 1 {
				t.Fatalf("session identity: %v %v", entries, err)
			}
			history, raw := c.session(entries[0].Name())
			var starts []string
			for _, e := range history {
				if e["type"] == "tool.started" {
					starts = append(starts, e["data"].(obj)["id"].(string))
				}
			}
			if !slices.Equal(starts, []string{"active"}) || !strings.Contains(raw, `"status":"cancelled"`) || !strings.Contains(raw, `"status":"stopped"`) {
				t.Fatalf("exit lost durable Stop outcome or dispatched later work: %s", raw)
			}
			// A separate controller can acquire the journal only after exit.
			resume := configuredCheck(c.cmd("", "resume", entries[0].Name()), tuiDrainCheckArgv("launch")...)
			resume.Stdin = strings.NewReader("")
			if out, err := resume.CombinedOutput(); err != nil {
				t.Fatalf("exit retained session lease: %v %s", err, out)
			}
		})
	}
}

func TestTUIStopCancelsFocusedApprovalWithoutApplyingOrExiting(t *testing.T) {
	c := newCLI(t)
	c.file("hello.txt", "user bytes")
	server := editServer(t, []obj{editCall("cancelled", "hello.txt", "must not apply")}, nil)
	p := startTUI(t, c, server.URL)
	p.keys("edit\r")
	p.see("Review pending: cancelled")
	p.keys("\x12")
	p.see(`+ "must not apply"`)
	p.keys("\tlocal reason")
	p.see("reason: local reason")
	p.keys("\x13y") // Stop even while editing a reason; a late y cannot approve.
	p.see("task.finished: stopped")
	c.content("hello.txt", "user bytes")
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("session identity: %v %v", entries, err)
	}
	_, raw := c.session(entries[0].Name())
	if strings.Contains(raw, `"type":"tool.started"`) || !strings.Contains(raw, `"decision":"cancelled"`) || !strings.Contains(raw, `"status":"stopped"`) {
		t.Fatalf("cancelled review started an effect or lost cancellation: %s", raw)
	}
	p.keys("\x04")
	p.restored(0)
}

// A detached fixture process retains only the check's output pipe. The real
// project-check launcher and ordinary child are still killed by shared Stop.
// This creates a bounded, independently releasable drain window, not a sleep
// hoping to catch a transient UI frame. No production cancellation is mocked.
func TestTUIStopDrainProcess(t *testing.T) {
	if len(os.Args) != 4 || os.Args[1] != "-test.run=^TestTUIStopDrainProcess$" || os.Args[2] != "--" {
		return
	}
	switch os.Args[3] {
	case "launch":
		drain := exec.Command(os.Args[0], tuiDrainCheckArgv("pipe")[1:]...)
		drain.Stdout, drain.Stderr = os.Stdout, os.Stderr
		drain.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := drain.Start(); err != nil {
			os.Exit(95)
		}
		check := exec.Command(os.Args[0], projectCheckArgv("hold")[1:]...)
		check.Stdout, check.Stderr = os.Stdout, os.Stderr
		if err := check.Run(); err != nil {
			os.Exit(95)
		}
		os.Exit(0)
	case "pipe":
		lock, err := os.OpenFile("drain.lock", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil || os.WriteFile("drain.ready", nil, 0600) != nil {
			os.Exit(96)
		}
		for deadline := time.Now().Add(14 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat("drain.release"); err == nil {
				break
			}
		}
		// Close explicitly before os.Exit (the race runtime can delay exit).
		_ = os.Stdout.Close()
		_ = os.Stderr.Close()
		_ = lock.Close()
		os.Exit(0)
	default:
		os.Exit(92)
	}
}

func tuiDrainCheckArgv(mode string) []string {
	return []string{os.Args[0], "-test.run=^TestTUIStopDrainProcess$", "--", mode}
}

func waitForTUIDrain(t *testing.T, c cliFixture) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(c.workspace, "drain.ready")); err == nil {
			assertTUILockHeld(t, filepath.Join(c.workspace, "drain.lock"))
			return
		}
	}
	t.Fatal("independent output-pipe holder never became ready")
}

func releaseTUIDrain(t *testing.T, c cliFixture) {
	t.Helper()
	c.file("drain.release", "release")
	if _, err := os.Stat(filepath.Join(c.workspace, "drain.lock")); err == nil {
		c.waitForUnlocked("drain.lock", time.Second)
	}
}

func assertTUIStillStopping(t *testing.T, c cliFixture, p *terminal) {
	t.Helper()
	select {
	case <-p.processDone:
		t.Fatal("TUI exited before shared core cleanup returned")
	default:
	}
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("session identity: %v %v", entries, err)
	}
	_, raw := c.session(entries[0].Name())
	if strings.Contains(raw, `"type":"task.finished"`) || strings.Contains(raw, `"type":"tool.completed"`) {
		t.Fatalf("fixture failed to hold core before terminal outcome: %s", raw)
	}
	p.mu.Lock()
	screen := p.view.String()
	p.mu.Unlock()
	if !strings.Contains(screen, "stopping") || strings.Contains(screen, "task.finished") || strings.Contains(screen, "idle") {
		t.Fatalf("Stop claimed completion before core returned: %s", screen)
	}
}

func assertTUILockHeld(t *testing.T, path string) {
	t.Helper()
	lock, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("expected independent active lease for %s: %v", path, err)
	}
}

func assertTUILockReleased(t *testing.T, path string) {
	t.Helper()
	lock, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return
		} else if !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Fatal(err)
		}
	}
	t.Fatalf("lease still held after terminal Stop outcome: %s", path)
}
