//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestTUIStartupProduction(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "thras")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build production executable: %v\n%s", err, out)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "unexpected provider request", 400)
	}))
	defer server.Close()
	launch := func(c cliFixture, args ...string) func(*exec.Cmd) {
		return func(cmd *exec.Cmd) {
			browserDir := filepath.Join(c.home, "browser-bin")
			if err := os.MkdirAll(browserDir, 0700); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"open", "xdg-open"} {
				if err := os.WriteFile(filepath.Join(browserDir, name), []byte("#!/bin/sh\n: > \"$HOME/browser-called\"\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			cmd.Path, cmd.Args = bin, append([]string{bin}, args...)
			cmd.Env = append(cmd.Env, "PATH="+browserDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"HTTPS_PROXY="+server.URL, "HTTP_PROXY="+server.URL, "NO_PROXY=", "ALL_PROXY="+server.URL,
				"STARTUP_CUSTOM_KEY="+testKey)
		}
	}
	t.Run("abandoned setup", func(t *testing.T) { startupAbandonedSetup(t, launch) })
	t.Run("fresh chat", func(t *testing.T) { startupFreshChat(t, launch, server.URL) })
	t.Run("broken defaults", func(t *testing.T) { startupBrokenDefaults(t, launch, server.URL) })
	t.Run("non-TTY", func(t *testing.T) { startupNonTTY(t, launch) })
	if calls.Load() != 0 {
		t.Errorf("startup made %d provider requests", calls.Load())
	}
}

type startupLaunch func(cliFixture, ...string) func(*exec.Cmd)

const startupConfig = `schema: thras.config/v1
model: {default_route: %s}
providers:
  fixture: {kind: openai-chat-completions, base_url: '%s/v1'}
accounts:
  fixture: {endpoint: fixture, credential: 'env:%s'}
routes:
  saved: {account: fixture, model: saved-offline-model}
`

func startupAbandonedSetup(t *testing.T, launch startupLaunch) {
	for _, entry := range []string{"bare", "tui"} {
		t.Run(entry, func(t *testing.T) {
			c, source := worktreeFixture(t)
			c.file("tracked.txt", "baseline\n")
			worktreeGit(t, source, "add", ".")
			worktreeGit(t, source, "commit", "-qm", "base")
			args := []string(nil)
			if entry == "tui" {
				args = []string{"tui", "--workspace", "worktree"}
			}
			p := startTUI(t, c, "", launch(c, args...))
			p.see("Connection setup")
			p.see("Composer disabled")
			p.seeFlow("No saved default model route")
			p.resize(90, 28)
			p.keys("openai\r")
			p.see("Model ID")
			p.keys("offline-model\r")
			p.seeFlow("Local prerequisites ready; remote access and tool compatibility not checked")
			p.keys("this is not a prompt\r")
			// A completed draft still has no session resources while the process is alive.
			assertSetupHasNoResources(t, c)
			if entry == "bare" {
				p.keys("\x04")
			} else if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			p.restored(0)
			assertSetupHasNoResources(t, c)
			if refs := worktreeGit(t, source, "for-each-ref", "--format=%(refname)", "refs/heads"); strings.Contains(refs, "thras/") {
				t.Fatalf("setup left task refs: %s", refs)
			}
		})
	}
}

func assertSetupHasNoResources(t *testing.T, c cliFixture) {
	t.Helper()
	for _, path := range []string{filepath.Join(c.home, "state"), filepath.Join(c.home, ".config"), filepath.Join(c.home, "browser-called"), filepath.Join(c.workspace, ".git", "worktrees")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("setup created unexpected path %s: %v", path, err)
		}
	}
	dir, err := os.Open(c.workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatalf("setup holds or blocks the checkout writer lease: %v", err)
	}
}

func startupBrokenDefaults(t *testing.T, launch startupLaunch, endpoint string) {
	for _, tc := range []struct{ name, route, credential, reason string }{
		{"missing alias", "missing", "STARTUP_CUSTOM_KEY", "configured default model route does not exist"},
		{"missing key", "saved", "STARTUP_MISSING_KEY", "custom credential is missing or invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			path := filepath.Join(c.home, ".config", "thras", "config.yaml")
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			config := fmt.Sprintf(startupConfig, tc.route, endpoint, tc.credential)
			if err := os.WriteFile(path, []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			p := startTUI(t, c, "", launch(c, "tui"), func(cmd *exec.Cmd) { cmd.Env = append(cmd.Env, "STARTUP_MISSING_KEY=") })
			p.see("Composer disabled")
			p.seeFlow(tc.reason)
			p.keys("\x04")
			p.restored(0)
			if data, err := os.ReadFile(path); err != nil || string(data) != config {
				t.Fatalf("setup changed saved configuration: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(c.home, "state")); !os.IsNotExist(err) {
				t.Fatalf("setup created state: %v", err)
			}
		})
	}
}

func startupNonTTY(t *testing.T, launch startupLaunch) {
	c := newCLI(t)
	for _, args := range [][]string{nil, {"tui"}} {
		cmd := c.cmd("")
		launch(c, args...)(cmd)
		output, err := cmd.CombinedOutput()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 2 || !strings.Contains(string(output), "thras chat or thras run --output jsonl") {
			t.Fatalf("args %v: %v, %s", args, err, output)
		}
	}
	for _, tc := range []struct {
		args []string
		code int
		text string
	}{
		{[]string{"--help"}, 0, "Usage: thras run"},
		{[]string{"tui", "--help"}, 0, "Usage: thras tui"},
		{[]string{"--provider", "openai"}, 2, "Usage: thras run"},
	} {
		cmd := c.cmd("")
		launch(c, tc.args...)(cmd)
		out, err := cmd.CombinedOutput()
		code := 0
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if code != tc.code || !strings.Contains(string(out), tc.text) {
			t.Fatalf("%v: exit %d: %s", tc.args, code, out)
		}
	}
	for _, path := range []string{"state", ".config", "browser-called"} {
		if _, err := os.Lstat(filepath.Join(c.home, path)); !os.IsNotExist(err) {
			t.Fatalf("non-TTY startup touched %s: %v", path, err)
		}
	}
}

func startupFreshChat(t *testing.T, launch startupLaunch, endpoint string) {
	c := newCLI(t)
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(startupConfig, "saved", endpoint, "STARTUP_CUSTOM_KEY")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, tc := range []struct {
		args  []string
		model string
	}{
		{nil, "saved-offline-model"},
		{[]string{"tui"}, "saved-offline-model"},
		{[]string{"tui", "--provider", "openai", "--model", "temporary-model"}, "temporary-model"},
		{nil, "saved-offline-model"},
	} {
		p := startTUI(t, c, "", launch(c, tc.args...))
		screen := p.seeFlow(tc.model)
		matches := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(screen)
		if len(matches) != 2 || ids[matches[1]] {
			t.Fatalf("did not open a fresh session: %s", screen)
		}
		id := matches[1]
		ids[id] = true
		p.keys("\x04")
		p.restored(0)
		events, _ := c.session(id)
		if len(events) != 1 || events[0]["data"].(obj)["model"] != tc.model {
			t.Fatalf("expected only the selected route's session header, got %v", eventTypes(events))
		}
	}
	cmd := c.cmd("")
	launch(c, "tui", "--provider", "invalid")(cmd)
	refusedTUIResume(t, cmd, "unknown provider")
	if data, err := os.ReadFile(path); err != nil || string(data) != config {
		t.Fatalf("startup changed saved configuration: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != len(ids) {
		t.Fatalf("unexpected journal inventory: %v (%v)", entries, err)
	}
	if _, err := os.Lstat(filepath.Join(c.home, "browser-called")); !os.IsNotExist(err) {
		t.Fatalf("startup opened browser: %v", err)
	}
}
