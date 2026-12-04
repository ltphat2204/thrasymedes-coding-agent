//go:build darwin || linux

package main

import (
	"encoding/json"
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
				"XDG_CONFIG_HOME="+filepath.Join(c.home, ".config"), "STARTUP_CUSTOM_KEY="+testKey)
		}
	}
	t.Run("abandoned setup", func(t *testing.T) { startupAbandonedSetup(t, launch) })
	t.Run("complete API setup", func(t *testing.T) {
		c := newCLI(t)
		p := startTUI(t, c, "", launch(c))
		p.see("Connection setup")
		screen := p.see("Model ID >")
		if strings.Contains(screen, "Select a connection route") || strings.Contains(screen, "ChatGPT") {
			t.Fatal("configured API key should skip route selection")
		}
		p.keys("offline-api-model\r")
		p.see("Complete setup")
		assertSetupHasNoResources(t, c)
		p.keys("\r")
		p.see("Session:")
		path := filepath.Join(c.home, ".config", "thras", "config.yaml")
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "offline-api-model") || strings.Contains(string(data), testKey) {
			t.Fatal("missing or unsafe saved route", err)
		}
		p.keys("\x04")
		p.restored(0)
		for _, args := range [][]string{nil, {"tui"}} {
			p := startTUI(t, c, "", launch(c, args...))
			p.see("Session:")
			p.resize(100, 26)
			screen := p.see("offline-api-model")
			id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(screen)[1]
			p.see("per-edit approval")
			p.keys("\x04")
			p.restored(0)
			events, _ := c.session(id)
			pin := events[0]["data"].(obj)
			if len(events) != 1 || pin["provider"] != "openai" || pin["endpoint"] != "https://api.openai.com/v1" || pin["account"] != "env:OPENAI_API_KEY" || pin["model"] != "offline-api-model" {
				t.Fatal("unexpected API session pin or extra events")
			}
		}
		startupAPISharedCLI(t, c, "offline-api-model")
	})
	t.Run("API provider actions", func(t *testing.T) { startupProviderAPIActions(t, launch) })
	t.Run("API config conflict", func(t *testing.T) { startupAPIConflict(t, launch) })
	t.Run("API untrusted destination", func(t *testing.T) {
		c := newCLI(t)
		dir := filepath.Join(c.home, ".config", "thras")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "config.yaml")
		const original = "schema: thras.config/v1\n"
		target := filepath.Join(c.home, "original")
		if err := os.WriteFile(target, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		p := startTUI(t, c, "", launch(c))
		p.see("Select a connection route")
		p.keys("\x1b[B\r")
		p.see("Model ID")
		p.keys("offline-api-model\r\r")
		p.seeFlow("could not read trusted user config")
		p.see("Composer disabled")
		p.keys("\x04")
		p.restored(0)
		if data, err := os.ReadFile(target); err != nil || string(data) != original {
			t.Fatal("unsafe destination changed the target", err)
		}
		if _, err := os.Lstat(filepath.Join(c.home, "state")); !os.IsNotExist(err) {
			t.Fatal("unsafe destination opened a session", err)
		}
	})
	t.Run("API cancel pending save", func(t *testing.T) {
		c := newCLI(t)
		home, err := os.Open(c.home)
		if err != nil {
			t.Fatal(err)
		}
		defer home.Close()
		if err := unix.Flock(int(home.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			t.Fatal(err)
		}
		p := startTUI(t, c, "", launch(c))
		p.see("Connection setup")
		draftStartupAPI(p)
		p.keys("\r\r\x1b")
		p.see("Saving default route")
		p.keys("\x04")
		p.restored(0)
		assertSetupHasNoResources(t, c)
	})
	t.Run("API saved before open failure", func(t *testing.T) { startupAPIOpenFailure(t, launch) })
	t.Run("API missing credential", func(t *testing.T) {
		c := newCLI(t)
		p := startTUI(t, c, "", launch(c), func(cmd *exec.Cmd) { cmd.Env = append(cmd.Env, "OPENAI_API_KEY=") })
		p.see("> ChatGPT")
		p.keys("\x1b[B")
		p.see("> OpenAI API")
		p.keys("\x1b[A")
		p.see("> ChatGPT")
		p.keys("\x1b[B\r")
		p.see("Model ID")
		p.keys("offline-api-model\r")
		p.seeFlow("set OPENAI_API_KEY")
		p.keys("\x04")
		p.restored(0)
		assertSetupHasNoResources(t, c)
	})
	t.Run("fresh chat", func(t *testing.T) { startupFreshChat(t, launch, server.URL) })
	t.Run("broken defaults", func(t *testing.T) { startupBrokenDefaults(t, launch, server.URL) })
	t.Run("API key preferred over usable custom", func(t *testing.T) {
		c := newCLI(t)
		path := filepath.Join(c.home, ".config", "thras", "config.yaml")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		config := strings.Replace(fmt.Sprintf(startupConfig, "saved", server.URL, "STARTUP_CUSTOM_KEY"), "model: {default_route: saved}\n", "", 1)
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		p := startTUI(t, c, "", launch(c))
		p.see("Draft route: openai")
		p.see("Model ID >")
		p.keys("\x04")
		p.restored(0)
		assertCustomSetupNoSession(t, c)
		if after, err := os.ReadFile(path); err != nil || string(after) != config {
			t.Fatal("draft changed config", err)
		}
	})
	t.Run("non-TTY", func(t *testing.T) { startupNonTTY(t, launch) })
	t.Run("ordinary CLI still selects the implicit API route", func(t *testing.T) {
		startupImplicitCLI(t, launch)
	})
	if calls.Load() != 0 {
		t.Errorf("startup made %d provider requests", calls.Load())
	}
}

func startupAPISharedCLI(t *testing.T, c cliFixture, defaultModel string) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := defaultModel
		if calls.Add(1) == 2 {
			want = "invocation-only"
		}
		if body := readRequest(t, r); !strings.Contains(body, `"model":"`+want+`"`) {
			t.Errorf("shared CLI selected the wrong model; wanted %s", want)
		}
		answer(w, "scripted API answer", nil)
	}))
	defer server.Close()
	for _, flags := range [][]string{nil, {"--model", "invocation-only"}, nil} {
		args := append([]string{"run", "--output", "jsonl"}, flags...)
		out, err := c.cmd(server.URL, append(args, "offline test instruction")...).Output()
		if err != nil || !strings.Contains(string(out), "scripted API answer") || len(records(t, string(out))) == 0 {
			t.Fatal("shared CLI could not use API default or override in JSONL mode", err)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("unexpected number of explicit CLI calls")
	}
}

func startupAPIConflict(t *testing.T, launch startupLaunch) {
	c := newCLI(t)
	p := startTUI(t, c, "", launch(c))
	p.see("Connection setup")
	draftStartupAPI(p)
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const intervening = "schema: thras.config/v1\nindependent: true\n"
	if err := os.WriteFile(path, []byte(intervening), 0600); err != nil {
		t.Fatal(err)
	}
	p.keys("\r")
	p.seeFlow("user configuration changed")
	p.see("Composer disabled")
	p.keys("\r\r")
	if _, err := os.Lstat(filepath.Join(c.home, "state")); !os.IsNotExist(err) {
		t.Fatalf("save conflict opened a session: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != intervening {
		t.Fatal("save conflict overwrote another writer", err)
	}
	p.keys("\x1b")
	p.see("Select a connection route")
	p.keys("\x1b[B\r")
	draftStartupAPI(p)
	p.keys("\r")
	p.see("Session:")
	p.keys("\x04")
	p.restored(0)
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "independent: true") {
		t.Fatal("explicit reselection failed to preserve intervening settings", err)
	}
}

func startupAPIOpenFailure(t *testing.T, launch startupLaunch) {
	c := newCLI(t)
	// Prevent the shared session lifecycle from creating its journal. The
	// configuration destination is independent of the state directory.
	state := filepath.Join(c.home, "state")
	if err := os.WriteFile(state, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	p := startTUI(t, c, "", launch(c, "tui", "--auto-write"))
	p.see("Connection setup")
	draftStartupAPI(p)
	p.keys("\r\r")
	p.seeFlow("Default saved, but the fresh session could not be opened")
	p.see("Composer disabled")
	p.keys("\x04")
	p.restored(0)
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "openai_default:") || strings.Contains(string(data), "auto-write") {
		t.Fatal("failed open lost the saved default or persisted authority", err)
	}
}

func draftStartupAPI(p *terminal) {
	p.see("Model ID >")
	p.keys("offline-api-model\r")
	p.see("Complete setup")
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
			p.see("Model ID >")
			p.keys("offline-model\r")
			p.seeFlow("Local prerequisites ready; remote access and tool compatibility not checked")
			p.keys("this is not a prompt")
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
			p.see("Select a connection route")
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

func startupImplicitCLI(t *testing.T, launch startupLaunch) {
	t.Helper()
	c := newCLI(t)
	ids := map[string]bool{}
	for _, format := range []string{"text", "json", "jsonl"} {
		cmd := c.cmd("")
		launch(c, "chat", "--output", format)(cmd)
		cmd.Stdin = strings.NewReader("\n")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("chat %s: %v (%s)", format, err, stderr.String())
		}
		match := regexp.MustCompile(`[a-f0-9]{32}`).FindString(stderr.String())
		if match == "" || ids[match] {
			t.Fatalf("chat %s did not report a fresh session on stderr: %q", format, stderr.String())
		}
		ids[match] = true
		var decoded []obj
		switch format {
		case "text":
			if len(out) != 0 {
				t.Fatalf("idle text chat wrote to stdout: %q", out)
			}
		case "json":
			if err := json.Unmarshal(out, &decoded); err != nil {
				t.Fatalf("idle JSON chat: %v", err)
			}
		case "jsonl":
			decoded = records(t, string(out))
		}
		if format != "text" && (len(decoded) != 1 || decoded[0]["type"] != "session.idle" || decoded[0]["session_id"] != match) {
			t.Fatalf("unexpected idle %s output: %s", format, out)
		}
		events, _ := c.session(match)
		pin := events[0]["data"].(obj)
		if len(events) != 1 || pin["provider"] != "openai" || pin["model"] != "gpt-4.1-mini" {
			t.Fatalf("unexpected %s chat pin: %d events, provider=%v model=%v", format, len(events), pin["provider"], pin["model"])
		}
	}
	if _, err := os.Lstat(filepath.Join(c.home, ".config")); !os.IsNotExist(err) {
		t.Fatalf("implicit CLI selection persisted configuration: %v", err)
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
