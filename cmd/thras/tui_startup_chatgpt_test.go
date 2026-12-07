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
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestStartupChatGPTLoginDrainsBeforeRestoringTerminal(t *testing.T) {
	for _, exit := range []string{"escape returns to setup", "ctrl-d", "sigterm"} {
		t.Run(exit, func(t *testing.T) {
			c := newCLI(t)
			started, draining, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			var browser atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/registrations":
					accountJSON(w, accountReply{})
				case "/browser":
					if browser.Add(1) != 1 {
						t.Error("duplicate browser request")
						return
					}
					close(started)
					<-r.Context().Done()
				case "/drain":
					close(draining)
					<-release
					accountJSON(w, accountReply{})
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
			}))
			defer server.Close()
			defer unblock()
			p := startTUI(t, c, server.URL, accountProcess(server.URL), func(cmd *exec.Cmd) {
				cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
				cmd.Env = append(cmd.Env, "THRAS_TEST_ACCOUNT_DRAIN=yes", "OPENAI_API_KEY=")
			})
			wait := func(ch <-chan struct{}) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(5 * time.Second):
					t.Fatal("browser adapter did not reach expected state")
				}
			}
			p.see("> ChatGPT")
			p.keys("\x1b[B")
			p.see("> OpenAI API")
			p.keys("\x1b[A")
			p.see("> ChatGPT")
			if browser.Load() != 0 {
				t.Fatal("navigation triggered login")
			}
			p.keys("\r")
			wait(started)
			if exit == "escape returns to setup" {
				p.keys("\x1b")
				wait(draining)
				p.see("ChatGPT sign-in cancellation pending")
				p.keys("\r")
			} else {
				p.keys("\x1bOQ")
			}
			p.see("input ignored")
			p.see("Composer disabled")
			if exit == "escape returns to setup" {
				unblock()
				p.seeFlow("ChatGPT sign-in cancelled")
				p.see("Draft route: chatgpt")
				p.keys("\x04")
			} else {
				if exit == "ctrl-d" {
					p.keys("\x04")
				} else if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
				wait(draining)
				p.see("Waiting for setup operation before exit")
				select {
				case <-p.processDone:
					t.Fatal("exited before the adapter finished")
				default:
				}
				unblock()
			}
			p.restored(0)
			assertSetupHasNoResources(t, c)
			assertNoAccountSecrets(t, p)
		})
	}
}

func startStartupChatGPT(t *testing.T, c cliFixture, server string) *terminal {
	t.Helper()
	return startTUI(t, c, server, func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
		cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
		cmd.Env = append(cmd.Env, "THRAS_SCRIPTED_CONSENT=")
	})
}

func TestStartupChatGPTFailedLoginKeepsReviewedDraft(t *testing.T) {
	c := newCLI(t)
	good := planServer(t, "", nil)
	loginPlan(t, c, good.URL)
	bad := planServer(t, "bad-nonce", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"models":[{"slug":"retained-plan-model","visibility":"list"}]}`)
			return
		}
		t.Errorf("unexpected remote operation: %s", r.URL.Path)
		http.Error(w, "unexpected operation", 400)
	})
	p := startStartupChatGPT(t, c, bad.URL)
	p.see("Draft route: chatgpt")
	p.see("> retained-plan-model")
	p.keys("\r")
	p.see("Complete setup")
	p.keys("\x1bOQ")
	p.seeFlow("ChatGPT sign-in failed")
	p.see("Draft model: retained-plan-model")
	p.see("Complete setup")
	assertSetupHasNoResources(t, c)
	p.keys("\r")
	p.see("Session:")
	p.keys("\x04")
	p.restored(0)
	assertNoAccountSecrets(t, p)
}

func TestStartupChatGPTRememberedConnection(t *testing.T) {
	c := newCLI(t)
	var catalogs atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			catalogs.Add(1)
			fmt.Fprint(w, `{"models":[{"slug":"offline-plan-model","display_name":"Discovered plan model","visibility":"list"}]}`)
			return
		}
		t.Errorf("unexpected remote operation: %s", r.URL.Path)
		http.Error(w, "unexpected operation", 400)
	})
	start := func() *terminal { return startStartupChatGPT(t, c, server.URL) }
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	p := start()
	p.see("Draft route: openai")
	p.keys("\x1b")
	p.see("> ChatGPT")
	p.keys("\r")
	p.seeFlow("ChatGPT sign-in succeeded")
	p.see("> offline-plan-model")
	p.keys("\x04")
	p.restored(0)
	assertSetupHasNoResources(t, c)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("login alone wrote default", err)
	}
	listed := expectExit(t, c.chatGPT(server.URL, "", "", "accounts", "list", "openai"), 0)
	id := strings.Fields(string(listed))[0]
	p = start()
	p.see("Draft route: chatgpt")
	p.seeFlow(id)
	p.see("> offline-plan-model")
	p.keys("\r")
	p.see("Complete setup")
	assertSetupHasNoResources(t, c)
	p.keys("\r")
	p.see("Session:")
	p.keys("\x04")
	p.restored(0)
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), id) || !strings.Contains(string(data), "offline-plan-model") {
		t.Fatal("missing complete default", err)
	}
	p = start()
	p.resize(120, 28)
	sessionID, journal := accountSession(t, c, p)
	p.keys("\x04")
	p.restored(0)
	events, _ := c.session(sessionID)
	pin := events[0]["data"].(obj)
	if catalogs.Load() != 2 {
		t.Fatalf("catalog requests outside picker boundary: %d", catalogs.Load())
	}
	if len(events) != 1 || pin["provider"] != "chatgpt" || pin["endpoint"] != "https://api.openai.com/v1" || pin["account"] != id || pin["model"] != "offline-plan-model" {
		t.Fatal("incorrect restart pin or extra events")
	}
	for _, secret := range []string{planAccess, planRefresh, testKey} {
		p.mu.Lock()
		leaked := strings.Contains(p.raw.String(), secret)
		p.mu.Unlock()
		if leaked || strings.Contains(string(data), secret) || strings.Contains(journal, secret) {
			t.Fatal("credential exposed")
		}
	}
	second := planServer(t, "different-subject", nil)
	created := expectExit(t, c.chatGPT(second.URL, "", "", "accounts", "login", "openai", "--new"), 0)
	other := regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(created))
	if other == "" || other == id {
		t.Fatal("test requires a separate registration")
	}
	expectExit(t, c.chatGPT(second.URL, "", "", "accounts", "use", "openai", "--account", other), 0)
	p = start()
	p.seeFlow("saved default belongs to a different ChatGPT account")
	p.see("Composer disabled")
	p.keys("\x04")
	p.restored(0)
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(data) {
		t.Fatal("identity drift rewrote the default")
	}
}
