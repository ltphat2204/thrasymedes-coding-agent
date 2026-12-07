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
	"testing"

	"golang.org/x/sys/unix"
)

const saveProviderKey = "\x1bOR" // F3
const openProviderKey = "\x1bOS" // F4

func reviewProvider(p *terminal, route, model string) {
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys(route + "\r")
	if route == "chatgpt" {
		if model == "future-default" {
			p.see("> open-only")
			p.keys("\x1b[B")
		} else {
			p.see("> " + model)
		}
		p.keys("\r")
	} else {
		p.see("Model ID")
		p.keys(model + "\r")
	}
	p.see("Save as default")
	p.see("Open new session")
}

func startupProviderAPIActions(t *testing.T, launch startupLaunch) {
	c := newCLI(t)
	p := startTUI(t, c, "", launch(c, "tui", "--provider", "openai", "--model", "temporary", "--auto-write", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, original := c.session(id)
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("explicit startup flags unexpectedly created a default", err)
	}
	reviewProvider(p, "openai", "future-model")
	p.keys(saveProviderKey + saveProviderKey + openProviderKey)
	p.seeFlow("Default saved; current session unchanged")
	p.see("Session: " + id)
	p.see("session auto-write")
	saved, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(saved), "future-model") || strings.Contains(string(saved), "auto-write") || strings.Contains(string(saved), "temporary") {
		t.Fatal("save did not persist only the reviewed default", err)
	}
	reviewProvider(p, "openai", "open-only")
	p.keys(openProviderKey + openProviderKey + saveProviderKey)
	next := regexp.MustCompile(`New session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("New session: "))[1]
	p.see("per-edit approval")
	p.keys("\x04")
	p.restored(0)
	if _, after := c.session(id); after != original {
		t.Fatal("actions modified original journal")
	}
	events, _ := c.session(next)
	if len(events) != 1 || events[0]["data"].(obj)["model"] != "open-only" {
		t.Fatal("open did not pin selected route without extra work")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(saved) {
		t.Fatal("open changed saved configuration", err)
	}
	assertProviderSessionCount(t, c, 2)
	restarted := startTUI(t, c, "", launch(c))
	restarted.see("future-model")
	restarted.see("per-edit approval")
	restarted.keys("\x04")
	restarted.restored(0)
	startupAPISharedCLI(t, c, "future-model")
	if after, err := os.ReadFile(path); err != nil || string(after) != string(saved) {
		t.Fatal("CLI override changed saved configuration", err)
	}
}

func assertProviderSessionCount(t *testing.T, c cliFixture, want int) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(c.home, "state", "thras", "sessions"))
	if err != nil || len(entries) != want {
		t.Fatalf("session inventory: got %d, want %d: %v", len(entries), want, err)
	}
}

func TestTUIProviderCustomAndChatGPTActions(t *testing.T) {
	for _, kind := range []string{"custom", "chatgpt"} {
		t.Run(kind, func(t *testing.T) {
			var server *httptest.Server
			var c cliFixture
			var launch func(...string) func(*exec.Cmd)
			var route, provider, endpoint, account string
			if kind == "custom" {
				server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Error("local custom route actions contacted provider")
					http.Error(w, "unexpected", 500)
				}))
				defer server.Close()
				c = customCLI(t, server.URL)
				route, provider, endpoint, account = "endpoint:lab-a", "openai-chat-completions", "lab-a "+server.URL+"/custom/v1", "gateway-a"
				launch = func(args ...string) func(*exec.Cmd) {
					return func(cmd *exec.Cmd) {
						fixture := customCommand(c, server.URL, args...)
						cmd.Args, cmd.Env = fixture.Args, fixture.Env
					}
				}
			} else {
				c = newCLI(t)
				server = planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
						t.Errorf("unexpected request %s", r.URL.Path)
						return
					}
					fmt.Fprint(w, `{"models":[{"slug":"open-only","visibility":"list"},{"slug":"future-default","visibility":"list"}]}`)
				})
				loginPlan(t, c, server.URL)
				route, provider, endpoint, account = "chatgpt", "chatgpt", "https://api.openai.com/v1", activeProviderAccount(t, c, server.URL)
				launch = providerTUIArgs
			}
			p := startTUI(t, c, server.URL, launch("tui", "--provider", "openai", "--model", "temporary", "--auto-write", "--workflow", "direct"))
			id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
			_, original := c.session(id)
			path := filepath.Join(c.home, ".config", "thras", "config.yaml")
			before, _ := os.ReadFile(path)
			reviewProvider(p, route, "open-only")
			p.keys(openProviderKey)
			next := regexp.MustCompile(`New session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("New session: "))[1]
			p.see("per-edit approval")
			after, _ := os.ReadFile(path)
			if string(after) != string(before) {
				t.Fatal("open implicitly saved a default")
			}
			checkPin := func(id, model string) {
				t.Helper()
				events, _ := c.session(id)
				pin := events[0]["data"].(obj)
				if len(events) != 1 || pin["provider"] != provider || pin["endpoint"] != endpoint || pin["account"] != account || pin["model"] != model {
					t.Fatalf("unexpected journal pin or extra events: %v", pin)
				}
			}
			checkPin(next, "open-only")
			_, opened := c.session(next)
			reviewProvider(p, route, "future-default")
			p.keys(saveProviderKey)
			p.seeFlow("Default saved; current session unchanged")
			p.see("open-only")
			assertProviderSessionCount(t, c, 2)
			if _, after := c.session(next); after != opened {
				t.Fatal("save touched the open pin")
			}
			if _, after := c.session(id); after != original {
				t.Fatal("actions touched the original journal")
			}
			p.keys("\x04")
			p.restored(0)
			restarted := startTUI(t, c, server.URL, launch("tui"))
			fresh := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(restarted.see("Session: "))[1]
			restarted.see("future-default")
			restarted.see("per-edit approval")
			restarted.keys("\x04")
			restarted.restored(0)
			checkPin(fresh, "future-default")
		})
	}
}

func TestTUIProviderSaveConflictDoesNotOpenOrRetry(t *testing.T) {
	c := newCLI(t)
	p := startTUI(t, c, "", providerTUIArgs("tui", "--provider", "openai", "--model", "original", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, prior := c.session(id)
	reviewProvider(p, "openai", "selected-not-saved")
	home, err := os.Open(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer home.Close()
	if err := unix.Flock(int(home.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	p.keys(saveProviderKey + openProviderKey + saveProviderKey + "\x1b")
	p.see("Saving default route")
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const intervening = "schema: thras.config/v1\nretained: true\n"
	if err := os.WriteFile(path, []byte(intervening), 0600); err != nil {
		t.Fatal(err)
	}
	if err := unix.Flock(int(home.Fd()), unix.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	p.seeFlow("Default not confirmed; current session unchanged")
	p.seeFlow("user configuration changed")
	p.keys(saveProviderKey + openProviderKey)
	if after, err := os.ReadFile(path); err != nil || string(after) != intervening {
		t.Fatal("conflict replaced the competing configuration", err)
	}
	assertResumeRefused(t, c.cmd("", "resume", id), "lock session log")
	p.keys("\x04")
	p.restored(0)
	assertProviderSessionCount(t, c, 1)
	if _, after := c.session(id); after != prior {
		t.Fatal("failed save modified the current session")
	}
}
