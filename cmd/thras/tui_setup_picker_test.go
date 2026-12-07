//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSetupChatGPTPickerAfterExplicitLogin(t *testing.T) {
	for _, bare := range []bool{false, true} {
		t.Run(fmt.Sprintf("bare=%t", bare), func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
					t.Error("unexpected request provenance")
					return
				}
				requests.Add(1)
				fmt.Fprint(w, `{"models":[{"slug":"signed-in-model","visibility":"list"}]}`)
			})
			p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) {
				cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
				if bare {
					cmd.Args = cmd.Args[:3]
				} else {
					cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
				}
				cmd.Env = append(cmd.Env, "OPENAI_API_KEY=", "THRAS_SCRIPTED_CONSENT=")
			})
			p.see("> ChatGPT")
			p.keys("\x1b[B")
			p.see("> OpenAI API")
			p.keys("\x1b[A")
			p.see("> ChatGPT")
			if requests.Load() != 0 {
				t.Fatal("navigation fetched catalog")
			}
			p.keys("\r")
			p.see("> signed-in-model")
			assertSetupHasNoResources(t, c)
			p.keys("\x04")
			p.restored(0)
			if requests.Load() != 1 {
				t.Fatal("wrong catalog count")
			}
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestSetupChatGPTPickerLoadingBackRetryAndResize(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	started := make(chan struct{})
	released := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(released) }) }
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			http.Error(w, "unexpected", 400)
			return
		}
		switch requests.Add(1) {
		case 1:
			close(started)
			<-released
			fmt.Fprint(w, `{"models":[{"slug":"stale-model","visibility":"list"}]}`)
		case 2:
			fmt.Fprint(w, `{"models":[]}`)
		case 3:
			http.Error(w, "credential-canary\x1b[2J", 500)
		default:
			fmt.Fprint(w, `{"models":[{"slug":"fresh-model","visibility":"list"}]}`)
		}
	})
	defer server.Close()
	defer release()
	loginPlan(t, c, server.URL)
	p := startStartupChatGPT(t, c, server.URL)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no discovery")
	}
	p.see("Loading models")
	p.keys("\r\r\x1b[B")
	p.resize(62, 18)
	p.see("Loading models")
	assertSetupHasNoResources(t, c)
	if requests.Load() != 1 {
		t.Fatal("duplicate discovery")
	}
	p.keys("\x1b")
	p.see("Select a connection route")
	release()
	p.keys("\r")
	p.see("No listable models")
	p.keys("r")
	p.see("Could not load models safely")
	p.keys("\r")
	p.see("> fresh-model")
	p.keys("\r")
	p.see("Draft model: fresh-model")
	p.keys("\x04")
	p.restored(0)
	assertSetupHasNoResources(t, c)
	if requests.Load() != 4 {
		t.Fatalf("requests=%d", requests.Load())
	}
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(raw, "credential-canary") {
		t.Fatal("raw error leaked")
	}
	assertNoAccountSecrets(t, p)
}

func TestSetupChatGPTPickerReauthenticationInvalidatesReviewedModel(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			return
		}
		if requests.Add(1) == 1 {
			fmt.Fprint(w, `{"models":[{"slug":"old-model","visibility":"list"}]}`)
		} else {
			fmt.Fprint(w, `{"models":[{"slug":"new-model","visibility":"list"}]}`)
		}
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
		cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
		cmd.Env = append(cmd.Env, "THRAS_SCRIPTED_CONSENT=signed-out-returning")
	})
	p.see("> old-model")
	p.keys("\r")
	p.see("Complete setup")
	expectExit(t, c.chatGPT(server.URL, "", "", "accounts", "logout", "openai"), 0)
	p.keys("\x1bOQ")
	p.see("ChatGPT connection changed")
	p.keys("\r")
	p.see("> new-model")
	assertSetupHasNoResources(t, c)
	p.keys("\x04")
	p.restored(0)
	if requests.Load() != 2 {
		t.Fatalf("requests=%d", requests.Load())
	}
}

func TestSetupChatGPTPickerLongListReviewRemainsVisible(t *testing.T) {
	c := newCLI(t)
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			return
		}
		models := []map[string]string{}
		for i := 0; i < 40; i++ {
			models = append(models, map[string]string{"slug": fmt.Sprintf("model-%02d", i), "display_name": fmt.Sprintf("Choice %02d", i), "visibility": "list"})
		}
		json.NewEncoder(w).Encode(map[string]any{"models": models})
	})
	loginPlan(t, c, server.URL)
	p := startStartupChatGPT(t, c, server.URL)
	p.see("> model-00")
	for i := 0; i < 32; i++ {
		p.keys("\x1b[B")
	}
	p.see("> model-32")
	p.resize(48, 12)
	p.see("> model-32")
	p.keys("\r")
	p.see("Draft model: model-32")
	p.see("Complete setup")
	assertSetupHasNoResources(t, c)
	p.keys("\x04")
	p.restored(0)
}

func TestSetupChatGPTPickerReviewsHighlightedModel(t *testing.T) {
	for _, bare := range []bool{false, true} {
		t.Run(fmt.Sprintf("bare=%t", bare), func(t *testing.T) { setupChatGPTPickerReviewsHighlightedModel(t, bare) })
	}
}

func setupChatGPTPickerReviewsHighlightedModel(t *testing.T, bare bool) {
	c := newCLI(t)
	var catalogs atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected operation: %s", r.URL.Path)
			http.Error(w, "unexpected", 400)
			return
		}
		catalogs.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{
			{"slug": "first-model", "display_name": "First choice", "visibility": "list"},
			{"slug": "second-model", "display_name": "Second choice " + planAccess + "\x1b[2J", "visibility": "list"},
			{"slug": "hidden-model", "visibility": "hide"},
		}})
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
		if bare {
			cmd.Args = cmd.Args[:3]
		} else {
			cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
		}
	})
	p.see("First choice")
	screen := p.see("> first-model")
	if strings.Contains(screen, "hidden-model") || strings.Contains(screen, "Model ID >") {
		t.Fatal("hidden model or manual ChatGPT input displayed")
	}
	p.keys("\x1b[B")
	p.see("> second-model")
	p.keys("\r")
	p.see("Draft model: second-model")
	p.see("Complete setup")
	assertSetupHasNoResources(t, c)
	if catalogs.Load() != 1 {
		t.Fatalf("catalog requests: %d", catalogs.Load())
	}
	if bare {
		p.keys("\x04")
		p.restored(0)
		assertSetupHasNoResources(t, c)
	} else {
		p.keys("\r")
		id, _ := accountSession(t, c, p)
		p.keys("\x04")
		p.restored(0)
		events, _ := c.session(id)
		pin := events[0]["data"].(obj)
		if len(events) != 1 || pin["provider"] != "chatgpt" || pin["model"] != "second-model" {
			t.Fatal("wrong pin or extra journal effects")
		}
		data, err := os.ReadFile(filepath.Join(c.home, ".config", "thras", "config.yaml"))
		if err != nil || !strings.Contains(string(data), "second-model") {
			t.Fatal("wrong saved model", err)
		}
	}
	assertNoAccountSecrets(t, p)
}
