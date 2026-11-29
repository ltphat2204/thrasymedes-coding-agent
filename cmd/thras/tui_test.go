//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode"

	"github.com/creack/pty"
	"github.com/hinshun/vt10x"
	"golang.org/x/term"
)

type terminal struct {
	t                               *testing.T
	master, slave                   *os.File
	cmd                             *exec.Cmd
	before                          *term.State
	exited                          chan error
	mu                              sync.Mutex
	view                            vt10x.Terminal
	raw                             strings.Builder
	readGate                        <-chan struct{}
	stopRead, readDone, processDone chan struct{}
}

func startTUI(t *testing.T, c cliFixture, server string, configure ...func(*exec.Cmd)) *terminal {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	p := &terminal{t: t, master: master, slave: slave, exited: make(chan error, 1), stopRead: make(chan struct{}), readDone: make(chan struct{}), processDone: make(chan struct{}), view: vt10x.New(vt10x.WithSize(80, 24), vt10x.WithWriter(master))}
	t.Cleanup(func() { master.Close(); slave.Close() })
	p.before, err = term.GetState(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(master, &pty.Winsize{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	p.cmd = c.cmdFor(30*time.Second, server, "tui", "--provider", "openai", "--workflow", "direct")
	p.cmd.Env = append(p.cmd.Env, "TERM=xterm-256color", "NO_COLOR=1", "XDG_CONFIG_HOME="+filepath.Join(c.home, "config"))
	for _, f := range configure {
		f(p.cmd)
	}
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = slave, slave, slave
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		close(p.stopRead)
		_ = p.cmd.Process.Kill()
		<-p.processDone
		_ = master.Close()
		_ = slave.Close()
		<-p.readDone
		if os.Getenv("M9_PREFLIGHT_EVIDENCE") != "" && os.Getenv("M9_PREFLIGHT_BINARY") != "" {
			p.mu.Lock()
			raw := p.raw.String()
			p.mu.Unlock()
			file, err := os.CreateTemp(c.home, "pty-*.log")
			if err != nil {
				t.Error(err)
			} else {
				_, err = file.WriteString(raw)
				_ = file.Close()
				if err != nil {
					t.Error(err)
				}
				t.Logf("retained production PTY: %s argv=%q", file.Name(), p.cmd.Args)
			}
		}
	})
	go func() { p.exited <- p.cmd.Wait(); close(p.processDone) }()
	go func() {
		defer close(p.readDone)
		buf := make([]byte, 4096)
		for {
			p.mu.Lock()
			gate := p.readGate
			p.mu.Unlock()
			if gate != nil {
				select {
				case <-gate:
				case <-p.stopRead:
					return
				}
			}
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
		return (strings.Contains(screen, "idle") || strings.Contains(screen, "Connection setup")) && strings.Contains(raw, "\x1b[?1049h")
	})
	active, err := term.GetState(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(p.before, active) {
		t.Fatal("TUI never entered raw terminal mode")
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

// Match text independently of hard wrapping, retaining byte-sensitive review
// assertions separately for the actual pre/postimages.
func (p *terminal) seeFlow(text string) string {
	p.t.Helper()
	compact := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, s)
	}
	return p.await(text, func(screen, _ string) bool { return strings.Contains(compact(screen), compact(text)) })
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
		p.t.Fatal("TUI did not exit")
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

func TestTUIStreamsProductionTurnAndRestoresTerminal(t *testing.T) {
	c := newCLI(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "offline streamed response", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("hello production\r")
	p.see("offline streamed response")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
}

func TestTUIFailedStreamRetainsCappedTailAndAllowsFreshTurn(t *testing.T) {
	c := newCLI(t)
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		if rounds.Add(1) == 1 {
			sse(w, "response.output_text.delta", obj{"delta": strings.Repeat("x", 20*1024) + " LOST-TAIL-SENTINEL\n"})
			return
		}
		answer(w, "second clean turn", nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("fail stream\r")
	p.see("task.finished: failed")
	p.see("LOST-TAIL-SENTINEL")
	p.keys("fresh turn\r")
	p.see("second clean turn")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
}

func TestTUICompletedResponseWithoutDeltasIsVisible(t *testing.T) {
	c := newCLI(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		complete(w, []obj{{"type": "message", "role": "assistant", "id": "msg_final", "status": "completed", "content": []obj{{"type": "output_text", "text": "completed without deltas", "annotations": []obj{}}}}}, nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("hello\r")
	p.see("completed without deltas")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
}

func TestTUIStreamScrollResizeAndSafeOutput(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	finish := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		requests.Add(1)
		sse(w, "response.output_text.delta", obj{"delta": "split"})
		sse(w, "response.output_text.delta", obj{"delta": " stream\n"})
		for i := 1; i <= 80; i++ {
			sse(w, "response.output_text.delta", obj{"delta": fmt.Sprintf("line %03d\n", i)})
			time.Sleep(20 * time.Millisecond)
		}
		select {
		case <-finish:
		case <-r.Context().Done():
			return
		}
		sse(w, "response.output_text.delta", obj{"delta": "\x1b"})
		sse(w, "response.output_text.delta", obj{"delta": "]52;c;INJECTED\a\r\u202e\n"})
		complete(w, []obj{{"type": "message", "role": "assistant", "id": "msg_safe", "status": "completed", "content": []obj{{"type": "output_text", "text": "stream complete", "annotations": []obj{}}}}}, nil)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("scroll\r")
	p.see("line 030")
	p.keys("draft survives\x1b[H")
	p.see("you: scroll")
	p.see("split stream")
	p.resize(44, 12)
	p.see("> draft survives")
	p.see("line 001")
	// Streaming does not pull a scrolled viewport to the tail.
	time.Sleep(900 * time.Millisecond)
	p.see("line 001")
	p.keys("\x1b[F")
	p.see("line 080")
	close(finish)
	p.see("task.finished: completed")
	p.see(`\x1b]52;c;INJECTED\a\r\u202e`)
	p.resize(100, 30)
	p.see("> draft survives")
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(raw, "\x1b]52;") || strings.ContainsRune(raw, '\u202e') {
		t.Fatal("terminal injection was emitted")
	}
	if requests.Load() != 1 {
		t.Fatal("resize restarted the turn")
	}
	p.keys("\x04")
	p.restored(0)
}

func TestTUIExactFocusedApprovalAndDenial(t *testing.T) {
	c := newCLI(t)
	c.file("hello.txt", "original\n")
	server := editServer(t, []obj{editCall("first", "hello.txt", "approved\n"), editCall("second", "hello.txt", "denied\n")}, func(results obj) {
		if results["first"].(obj)["error"] != nil || results["second"].(obj)["error"] != "action denied" {
			t.Errorf("wrong effects: %v", results)
		}
	})
	p := startTUI(t, c, server.URL)
	p.keys("edit hello\r")
	p.see("Review pending: first")
	// Ordinary composer text and Enter must never approve a request.
	p.keys("yn\r")
	p.see("A turn is already active")
	c.content("hello.txt", "original\n")
	p.keys("\x12") // Ctrl-R explicitly focuses this request.
	p.see("quoted bytes)")
	p.see(`- "original\n"`)
	p.see(`+ "approved\n"`)
	p.keys("\twhy not yet")
	p.see("reason: why not yet")
	c.content("hello.txt", "original\n")
	p.keys("\r") // Finish reason editing; Enter still does not approve.
	p.see("y approve")
	c.content("hello.txt", "original\n")
	p.keys("y")
	p.see("Review pending: second")
	p.keys("y") // A late key from the old request is only a composer draft.
	p.see("> y")
	c.content("hello.txt", "approved\n")
	p.keys("\x12")
	p.see(`+ "denied\n"`)
	p.keys("n")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("hello.txt", "approved\n")
	entries, _ := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if len(entries) != 1 {
		t.Fatalf("sessions: %v", entries)
	}
	history, raw := c.session(entries[0].Name())
	var decisions []string
	var starts []string
	for _, e := range history {
		if e["type"] == "approval.decided" {
			decisions = append(decisions, e["data"].(obj)["decision"].(string))
		}
		if e["type"] == "tool.started" {
			starts = append(starts, e["data"].(obj)["id"].(string))
		}
	}
	if !slices.Equal(decisions, []string{"approved", "denied"}) || !slices.Equal(starts, []string{"first"}) || strings.Contains(raw, "why not yet") {
		t.Fatalf("incorrect receipts or reason in model history: %s", raw)
	}
}

func TestTUIBackpressureRetainsDecisionsAndTerminalOutcome(t *testing.T) {
	c := newCLI(t)
	c.file("hello.txt", "before")
	flood := make(chan struct{})
	flooded := make(chan struct{})
	var rounds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if rounds.Add(1) > 1 {
			results := toolResults(t, body)
			if results["pressure-deny"].(obj)["error"] != "action denied" || results["pressure-allow"].(obj)["error"] != nil {
				t.Errorf("lost decisions: %v", results)
			}
			answer(w, "pressure finished", nil)
			return
		}
		sse(w, "response.output_text.delta", obj{"delta": "pressure ready\n"})
		select {
		case <-flood:
		case <-r.Context().Done():
			return
		}
		for i := 0; i < 3000; i++ {
			sse(w, "response.output_text.delta", obj{"delta": strings.Repeat("x", 100) + "\n"})
		}
		complete(w, []obj{{"type": "message", "role": "assistant", "id": "msg_pressure", "status": "completed", "content": []obj{{"type": "output_text", "text": "FINAL-PRESSURE-ANSWER", "annotations": []obj{}}}}, editCall("pressure-deny", "hello.txt", "denied"), editCall("pressure-allow", "hello.txt", "approved")}, nil)
		close(flooded)
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL)
	p.keys("pressure\r")
	p.see("pressure ready")
	gate := make(chan struct{})
	p.mu.Lock()
	p.readGate = gate
	p.mu.Unlock()
	// Stalling the real PTY consumer fills its kernel output buffer. The
	// provider is still free to emit transient deltas outside the UI loop.
	close(flood)
	select {
	case <-flooded:
	case <-time.After(5 * time.Second):
		close(gate)
		t.Fatal("stream blocked on presentation")
	}
	close(gate)
	p.see("Review pending: pressure-deny")
	p.seeFlow("transient stream coalesced")
	p.see("FINAL-PRESSURE-ANSWER")
	p.keys("\x12")
	p.see(`+ "denied"`)
	p.keys("n")
	p.see("Review pending: pressure-allow")
	c.content("hello.txt", "before")
	p.keys("\x12")
	p.see(`+ "approved"`)
	p.keys("y")
	p.see("task.finished: completed")
	p.see("decision: denied")
	p.see("decision: approved")
	p.keys("\x04")
	p.restored(0)
	c.content("hello.txt", "approved")
}

func TestTUILongReviewAndTooSmallRefusal(t *testing.T) {
	c := newCLI(t)
	before := "BEFORE-START " + strings.Repeat("b", 6500) + " BEFORE-END\n"
	after := "AFTER-START " + strings.Repeat("a", 6500) + " AFTER-END\n"
	c.file("long.txt", before)
	server := editServer(t, []obj{editCall("long", "long.txt", after)}, func(results obj) {
		if results["long"].(obj)["error"] != nil {
			t.Errorf("long edit failed: %v", results)
		}
	})
	p := startTUI(t, c, server.URL)
	p.keys("edit long\r")
	p.see("Review pending: long")
	p.keys("\x12")
	p.see("BEFORE-START")
	p.see("approval disabled until end")
	p.keys("y")
	time.Sleep(50 * time.Millisecond)
	c.content("long.txt", before)
	p.keys("\x1b[6~")
	p.see("bbbbbbbb")
	p.keys("\x1b[F")
	p.see(`AFTER-END\n"`)
	p.see("y approve")
	p.resize(18, 4)
	p.keys("y")
	time.Sleep(50 * time.Millisecond)
	c.content("long.txt", before)
	p.resize(80, 24)
	p.see(`AFTER-END\n"`)
	p.keys("y")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("long.txt", after)
}

func TestTUIStaleAndCanceledRequestsNeverApply(t *testing.T) {
	for _, mode := range []string{"stale", "cancel", "SIGTERM"} {
		t.Run(mode, func(t *testing.T) {
			c := newCLI(t)
			c.file("hello.txt", "before")
			server := editServer(t, []obj{editCall("refused", "hello.txt", "after")}, func(results obj) {
				if mode != "stale" || !strings.Contains(fmt.Sprint(results), "stale") {
					t.Errorf("unexpected continuation: %v", results)
				}
			})
			p := startTUI(t, c, server.URL)
			p.keys("edit\r")
			p.see("Review pending: refused")
			p.keys("\x12")
			p.see(`+ "after"`)
			want := "before"
			switch mode {
			case "stale":
				c.file("hello.txt", "user sentinel")
				want = "user sentinel"
				p.keys("y")
				p.see("edit is stale")
				p.see("task.finished: completed")
				p.keys("\x04")
			case "cancel":
				p.keys("\x04y")
			case "SIGTERM":
				if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			p.restored(0)
			c.content("hello.txt", want)
			entries, _ := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
			history, raw := c.session(entries[0].Name())
			for _, e := range history {
				if e["type"] == "tool.started" {
					t.Fatalf("refused request started: %s", raw)
				}
			}
			if !strings.Contains(raw, `"type":"task.finished"`) {
				t.Fatalf("cleanup lost terminal outcome: %s", raw)
			}
			// Closing must release the actual session writer lease as well as the terminal.
			cmd := c.cmd("", "resume", entries[0].Name())
			cmd.Stdin = strings.NewReader("")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("session lease retained: %v %s", err, out)
			}
		})
	}
}

func TestTUIReviewsAllowedCommandAndDenialCannotStartIt(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("deny-check"), requestCheck("allow-check")}, func(results obj) {
		if results["deny-check"].(obj)["error"] != "action denied" || results["allow-check"].(obj)["check"].(obj)["status"] != "passed" {
			t.Errorf("command results: %v", results)
		}
	})
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { configuredCheck(cmd, projectCheckArgv("pass", "literal command marker")...) })
	p.keys("check\r")
	p.see("Review pending: deny-check")
	p.keys("\x12")
	p.seeFlow(`"pass", "literal command marker"`)
	p.keys("n")
	p.see("Review pending: allow-check")
	if _, err := os.Stat(filepath.Join(c.workspace, "check.marker")); !os.IsNotExist(err) {
		t.Fatal("denied command executed")
	}
	p.keys("\x12")
	p.seeFlow(`"pass", "literal command marker"`)
	p.keys("y")
	p.see("project check: passed")
	p.see("task.finished: completed")
	p.keys("\x04")
	p.restored(0)
	c.content("check.marker", "literal command marker")
}

func TestTUIExitJoinsActiveCommandBeforeRestoringTerminal(t *testing.T) {
	c := newCLI(t)
	server := toolServer(t, "run_project_check", []obj{requestCheck("active"), requestCheck("never")}, nil)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) { configuredCheck(cmd, projectCheckArgv("hold")...) })
	p.keys("check\r")
	p.see("Review pending: active")
	p.keys("\x12")
	p.seeFlow(`"hold"`)
	p.keys("y")
	c.waitForCheckChild()
	p.keys("\x04")
	p.restored(0)
	c.assertCheckChildStopped()
	entries, _ := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	history, raw := c.session(entries[0].Name())
	var starts []string
	for _, e := range history {
		if e["type"] == "tool.started" {
			starts = append(starts, e["data"].(obj)["id"].(string))
		}
	}
	if !slices.Equal(starts, []string{"active"}) || !strings.Contains(raw, `"status":"cancelled"`) || !strings.Contains(raw, `"status":"stopped"`) {
		t.Fatalf("cleanup lost effects/outcome: %s", raw)
	}
}

func TestTUIUnreviewableEditNeverOffersApproval(t *testing.T) {
	c := newCLI(t)
	c.file("hello.txt", "before")
	server := editServer(t, []obj{editCall("too-large", "hello.txt", strings.Repeat("x", 8193))}, func(results obj) {
		if !strings.Contains(fmt.Sprint(results), "at most 8192 bytes") {
			t.Errorf("unexpected refusal: %v", results)
		}
	})
	p := startTUI(t, c, server.URL)
	p.keys("edit\r")
	p.see("task.finished: completed")
	p.keys("\x12y")
	p.see("> y")
	p.keys("\x04")
	p.restored(0)
	c.content("hello.txt", "before")
	entries, _ := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	_, raw := c.session(entries[0].Name())
	if strings.Contains(raw, `"type":"approval.requested"`) || strings.Contains(raw, `"type":"tool.started"`) {
		t.Fatalf("uninspectable action offered/executed: %s", raw)
	}
}

func TestTUINoTTYDoesNotOpenSessionOrCallProvider(t *testing.T) {
	c := newCLI(t)
	out, err := c.cmd("", "tui").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "requires a TTY") || !strings.Contains(string(out), "line-oriented CLI") {
		t.Fatalf("no-TTY: %v %s", err, out)
	}
	entries, _ := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if len(entries) != 0 {
		t.Fatal("non-TTY opened a session")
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
