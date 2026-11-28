//go:build darwin || linux

package main_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/hinshun/vt10x"
	"golang.org/x/term"
)

var spikeBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "thras-tui-spike-")
	if err != nil {
		panic(err)
	}
	spikeBinary = filepath.Join(dir, "tui-spike")
	buildArgs := []string{"build", "-o", spikeBinary}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				buildArgs = append(buildArgs, "-race")
				fmt.Fprintln(os.Stderr, "spike binary race instrumentation: enabled")
			}
		}
	}
	build := exec.Command("go", append(buildArgs, ".")...)
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build spike: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type terminal struct {
	t             *testing.T
	master, slave *os.File
	cmd           *exec.Cmd
	before        *term.State
	exited        chan error
	mu            sync.Mutex
	view          vt10x.Terminal
	raw           strings.Builder
}

func startTerminal(t *testing.T) *terminal {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	p := &terminal{t: t, master: master, slave: slave, exited: make(chan error, 1), view: vt10x.New(vt10x.WithSize(80, 24), vt10x.WithWriter(master))}
	t.Cleanup(func() { master.Close(); slave.Close() })
	p.before, err = term.GetState(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(master, &pty.Winsize{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	p.cmd = exec.Command(spikeBinary)
	p.cmd.Env = append(os.Environ(), "TERM=xterm-256color", "NO_COLOR=1")
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = slave, slave, slave
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.cmd.Process.Kill() })
	go func() { p.exited <- p.cmd.Wait() }()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				p.mu.Lock()
				p.raw.Write(buf[:n])
				p.view.Write(buf[:n])
				p.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	p.await("initial layout", func(screen, raw string) bool {
		return strings.Contains(screen, "offline toolkit spike") && strings.Contains(raw, "\x1b[?1049h")
	})
	active, err := term.GetState(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(p.before, active) {
		t.Fatal("spike never entered raw terminal mode")
	}
	return p
}

func (p *terminal) await(label string, check func(string, string) bool) string {
	p.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var screen, raw string
	for time.Now().Before(deadline) {
		p.mu.Lock()
		screen, raw = p.view.String(), p.raw.String()
		p.mu.Unlock()
		if check(screen, raw) {
			return screen
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(raw) > 2000 {
		raw = raw[len(raw)-2000:]
	}
	p.t.Fatalf("timed out: %s\nscreen:\n%s\nraw tail: %q", label, screen, raw)
	return ""
}

func (p *terminal) see(text string) string {
	p.t.Helper()
	return p.await(text, func(screen, _ string) bool { return strings.Contains(screen, text) })
}

func (p *terminal) keys(keys string) {
	p.t.Helper()
	if _, err := p.master.WriteString(keys); err != nil {
		p.t.Fatal(err)
	}
}

func (p *terminal) restored(wantCode int) {
	p.t.Helper()
	select {
	case err := <-p.exited:
		code := 0
		if err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				p.t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		if code != wantCode {
			p.t.Fatalf("exit: got %d, want %d (%v)", code, wantCode, err)
		}
	case <-time.After(5 * time.Second):
		p.t.Fatal("spike did not exit")
	}
	p.await("alternate screen leave and cursor show", func(_, raw string) bool {
		leave := strings.LastIndex(raw, "\x1b[?1049l")
		return leave >= 0 && strings.Contains(raw[leave:], "\x1b[?25h") && strings.Contains(raw, "\x1b[?2004l")
	})
	after, err := term.GetState(int(p.master.Fd()))
	if err != nil {
		p.t.Fatal(err)
	}
	if !reflect.DeepEqual(p.before, after) {
		p.t.Fatalf("terminal state not restored: before=%+v after=%+v", p.before, after)
	}
}

func (p *terminal) resize(cols, rows uint16) {
	p.t.Helper()
	p.mu.Lock()
	p.view.Resize(int(cols), int(rows))
	p.mu.Unlock()
	if err := pty.Setsize(p.master, &pty.Winsize{Cols: cols, Rows: rows}); err != nil {
		p.t.Fatal(err)
	}
}

func TestResizeRetainsTranscriptAndDraftDuringStream(t *testing.T) {
	p := startTerminal(t)
	p.keys("keep-original AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA tail-marker\r")
	p.see("simulated 030")
	p.keys("composer draft survives resizing\x1b[H")
	p.see("you: keep-original")
	p.resize(44, 12)
	p.await("narrow layout wraps retained transcript above composer", func(screen, _ string) bool {
		lines := strings.Split(strings.TrimSuffix(screen, "\n"), "\n")
		return len(lines) == 12 && strings.Contains(screen, "tail-marker") && strings.Contains(lines[10], "> composer draft survives resizing") && strings.Contains(lines[11], "offline toolkit spike")
	})
	p.see("idle 080/080")
	p.keys("\x1b[F")
	p.see("simulated 080")
	p.keys("\x1b[H")
	p.see("tail-marker")
	p.resize(100, 30)
	p.see("you: keep-original AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA tail-marker")
	p.see("> composer draft survives resizing")
	p.keys("\x1b[F")
	p.see("simulated 080")
	p.keys("\x04")
	p.restored(0)
}

func TestScrollbackStaysPutWhileStreaming(t *testing.T) {
	p := startTerminal(t)
	p.keys("scroll\r")
	p.see("simulated 030")
	p.keys("scroll draft\x1b[5~") // Page Up leaves the stream tail.
	p.see("you: scroll")
	p.see("simulated 001")
	p.await("new chunks do not steal scrollback", func(screen, _ string) bool {
		return (strings.Contains(screen, "stream 06") || strings.Contains(screen, "stream 07")) && strings.Contains(screen, "simulated 001") && strings.Contains(screen, "> scroll draft") && !strings.Contains(screen, "simulated 060")
	})
	p.see("idle 080/080")
	p.keys("\x1b[F") // End rejoins the tail.
	p.see("simulated 080")
	p.see("> scroll draft")
	p.keys("\x1b[H") // Home proves the original transcript is still present.
	p.see("you: scroll")
	p.see("simulated 001")
	p.keys("\x04")
	p.restored(0)
}

func TestStreamingKeepsComposerUsable(t *testing.T) {
	p := startTerminal(t)
	p.keys("simulate\r")
	p.see("simulated 001")
	p.keys("draft while streaming")
	p.see("> draft while streaming")
	p.see("simulated 010")
	p.see("> draft while streaming")
	p.keys("\x04")
	p.restored(0)
}

func TestInterruptRestoresTerminalDuringStream(t *testing.T) {
	for _, mode := range []string{"Ctrl-C", "SIGINT", "SIGTERM"} {
		t.Run(mode, func(t *testing.T) {
			p := startTerminal(t)
			p.keys("interrupt\r")
			p.see("simulated 003")
			if mode == "Ctrl-C" {
				p.keys("\x03")
			} else {
				signal := syscall.SIGINT
				if mode == "SIGTERM" {
					signal = syscall.SIGTERM
				}
				if err := p.cmd.Process.Signal(signal); err != nil {
					t.Fatal(err)
				}
			}
			wantCode := 0
			if mode == "SIGINT" {
				wantCode = 1
			} // Bubble Tea returns ErrInterrupted.
			p.restored(wantCode)
		})
	}
}

func TestComposerAndNormalExitRestoreTerminal(t *testing.T) {
	p := startTerminal(t)
	p.keys("hello spike")
	p.see("> hello spike")
	p.keys("\r")
	p.see("you: hello spike")
	p.keys("draft survives")
	p.see("> draft survives")
	p.keys("\x04") // Ctrl-D: explicit normal exit, even with a draft.
	p.restored(0)
}
