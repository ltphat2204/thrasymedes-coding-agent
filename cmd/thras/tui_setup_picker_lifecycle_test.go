//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSetupChatGPTPickerRejectsAccountDrift(t *testing.T) {
	for _, stage := range []string{"discovery", "review", "completion"} {
		t.Run(stage, func(t *testing.T) {
			c := newCLI(t)
			var requests atomic.Int32
			started, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
					t.Error("incorrect catalog provenance")
					http.Error(w, "unexpected", 400)
					return
				}
				requests.Add(1)
				if stage == "discovery" {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					close(started)
					<-release
				}
				fmt.Fprint(w, `{"models":[{"slug":"account-bound-model","visibility":"list"}]}`)
			})
			defer server.Close()
			defer unblock()
			loginPlan(t, c, server.URL)
			listed := expectExit(t, c.chatGPT(server.URL, "", "", "accounts", "list", "openai"), 0)
			original := strings.Fields(string(listed))[0]
			otherServer := planServer(t, "different-subject", nil)
			created := expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "login", "openai", "--new"), 0)
			other := regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(created))
			if original == other || other == "" {
				t.Fatal("requires distinct identities")
			}
			expectExit(t, c.chatGPT(server.URL, "", "", "accounts", "use", "openai", "--account", original), 0)
			p := startStartupChatGPT(t, c, server.URL)
			if stage == "discovery" {
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					t.Fatal("no catalog")
				}
				p.see("Loading models")
			} else {
				p.see("> account-bound-model")
				if stage == "completion" {
					p.keys("\r")
					p.see("Complete setup")
				}
			}
			expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "use", "openai", "--account", other), 0)
			if stage == "discovery" {
				unblock()
			} else {
				p.keys("\r")
			}
			p.see("changed")
			p.see("Select a connection route")
			assertSetupHasNoResources(t, c)
			p.keys("\x04")
			p.restored(0)
			assertSetupHasNoResources(t, c)
			if requests.Load() != 1 {
				t.Fatalf("catalog requests=%d", requests.Load())
			}
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestSetupChatGPTPickerExitCancelsRequest(t *testing.T) {
	c := newCLI(t)
	started, cancelled := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			return
		}
		requests.Add(1)
		close(started)
		<-r.Context().Done()
		close(cancelled)
	})
	loginPlan(t, c, server.URL)
	p := startStartupChatGPT(t, c, server.URL)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no discovery")
	}
	p.see("Loading models")
	p.resize(46, 12)
	p.keys("\r\x04")
	p.restored(0)
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("request not cancelled")
	}
	if requests.Load() != 1 {
		t.Fatal("duplicate request")
	}
	assertSetupHasNoResources(t, c)
	assertNoAccountSecrets(t, p)
}
