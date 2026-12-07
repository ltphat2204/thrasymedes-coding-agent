//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderChatGPTPickerLoadingBackRetryAndExit(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Errorf("unexpected request %s", r.URL.Path)
			return
		}
		switch requests.Add(1) {
		case 1:
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			close(started)
			<-release
			fmt.Fprint(w, `{"models":[{"slug":"stale-model","visibility":"list"}]}`)
		case 2:
			fmt.Fprint(w, `{"models":[]}`)
		case 3:
			http.Error(w, "error-canary\x1b[2J", 500)
		default:
			fmt.Fprint(w, `{"models":[{"slug":"fresh-model","visibility":"list"}]}`)
		}
	})
	defer server.Close()
	defer unblock()
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--model", "original-model", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no discovery")
	}
	p.see("Loading models")
	p.keys("\r\r\x1b[B" + saveProviderKey + openProviderKey)
	p.resize(62, 18)
	p.see("Loading models")
	if requests.Load() != 1 {
		t.Fatal("duplicate request")
	}
	p.keys("\x1b")
	p.see("Route >")
	// A different route must remain manual, unaffected by the late old body.
	p.keys("openai\r")
	p.see("Model ID >")
	unblock()
	p.keys("manual-model\r")
	p.see("Open new session")
	p.keys("\x1b")
	p.see("per-edit approval · idle")
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	p.see("No listable models")
	p.keys("r")
	p.see("Could not load models safely")
	p.keys("\r")
	p.see("> fresh-model")
	p.keys("\x1b")
	p.see("Route >")
	p.keys("\x1b")
	p.see("original-model")
	p.keys("\x04")
	p.restored(0)
	if requests.Load() != 4 {
		t.Fatalf("requests=%d", requests.Load())
	}
	assertProviderSessionCount(t, c, 1)
	if _, after := c.session(id); after != before {
		t.Fatal("abandon changed journal")
	}
	if _, err := os.Stat(filepath.Join(c.home, ".config", "thras", "config.yaml")); !os.IsNotExist(err) {
		t.Fatal("abandon saved defaults", err)
	}
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(raw, "error-canary") || strings.Contains(raw, "stale-model") {
		t.Fatal("stale result or error escaped")
	}
	assertNoAccountSecrets(t, p)
}

func TestProviderChatGPTPickerRejectsAccountDrift(t *testing.T) {
	for _, stage := range []string{"discovery", "review", "save", "open"} {
		t.Run(stage, func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			started, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
					t.Errorf("wrong provenance %s", r.URL.Path)
					return
				}
				requests.Add(1)
				if stage == "discovery" {
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
					close(started)
					<-release
				}
				fmt.Fprint(w, `{"models":[{"slug":"account-bound-model","visibility":"list"}]}`)
			})
			defer server.Close()
			defer unblock()
			loginPlan(t, c, server.URL)
			original := activeProviderAccount(t, c, server.URL)
			otherServer := planServer(t, "different-subject", func(w http.ResponseWriter, r *http.Request) {
				t.Error("silently used other account")
				http.Error(w, "unexpected", 500)
			})
			created := expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "login", "openai", "--new"), 0)
			other := regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(created))
			if other == "" || other == original {
				t.Fatal("need distinct accounts")
			}
			expectExit(t, c.chatGPT(server.URL, "", "", "accounts", "use", "openai", "--account", original), 0)
			// Pin the original registration, then choose another active registration.
			p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "chatgpt", "--model", "original-model", "--workflow", "direct"))
			id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
			_, before := c.session(id)
			p.keys("/provider\r")
			p.see("Provider route")
			p.keys("chatgpt\r")
			if stage == "discovery" {
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					t.Fatal("no catalog")
				}
				p.see("Loading models")
			} else {
				p.see("> account-bound-model")
				if stage == "save" || stage == "open" {
					p.keys("\r")
					p.see("Open new session")
				}
			}
			expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "use", "openai", "--account", other), 0)
			switch stage {
			case "discovery":
				unblock()
			case "review":
				p.keys("\r")
			case "save":
				p.keys(saveProviderKey)
			case "open":
				p.keys(openProviderKey)
			}
			p.see("ChatGPT connection changed")
			p.see("Route >")
			// Old save/open keys cannot resurrect the invalidated review.
			p.keys(saveProviderKey + openProviderKey)
			p.keys("\x04")
			p.restored(0)
			assertProviderSessionCount(t, c, 1)
			if _, after := c.session(id); after != before {
				t.Fatal("drift modified current session")
			}
			if _, err := os.Stat(filepath.Join(c.home, ".config", "thras", "config.yaml")); !os.IsNotExist(err) {
				t.Fatal("drift saved", err)
			}
			if requests.Load() != 1 {
				t.Fatalf("requests=%d", requests.Load())
			}
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestProviderChatGPTPickerExitCancelsDiscovery(t *testing.T) {
	c := newCLI(t)
	started, cancelled := make(chan struct{}), make(chan struct{})
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			return
		}
		close(started)
		<-r.Context().Done()
		close(cancelled)
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--model", "original-model", "--workflow", "direct"))
	p.see("Session: ")
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no discovery")
	}
	p.keys("\x04")
	p.restored(0)
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("not cancelled")
	}
	assertProviderSessionCount(t, c, 1)
	assertNoAccountSecrets(t, p)
}
