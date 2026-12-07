//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestProviderChatGPTPickerJoinsCancelledDiscoveryBeforeRestore(t *testing.T) {
	for _, action := range []string{"exit", "back then API action"} {
		t.Run(action, func(t *testing.T) {
			c := newCLI(t)
			draining, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/models":
					<-r.Context().Done()
				case "/drain":
					close(draining)
					<-release
					fmt.Fprint(w, `{}`)
				default:
					t.Errorf("unexpected %s", r.URL.Path)
				}
			})
			defer server.Close()
			defer unblock()
			loginPlan(t, c, server.URL)
			p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) {
				cmd.Args[1] = "-test.run=^TestSetupPickerDrainProcess$"
				cmd.Args = append(cmd.Args[:4], "--provider", "openai", "--model", "original-model", "--workflow", "direct")
			})
			p.see("Session: ")
			p.keys("/provider\r")
			p.see("Provider route")
			p.keys("chatgpt\r")
			p.see("Loading models")
			if action == "exit" {
				p.keys("\x04")
			} else {
				p.keys("\x1b")
				p.see("Route >")
				p.keys("openai\r")
				p.see("Model ID >")
				p.keys("api-model\r")
				p.see("Open new session")
				p.keys(openProviderKey)
				p.see("Waiting for cancelled model discovery")
				assertProviderSessionCount(t, c, 1)
				p.keys("\x04")
			}
			select {
			case <-draining:
			case <-time.After(5 * time.Second):
				t.Fatal("not draining")
			}
			p.see("Waiting for model discovery before exit")
			select {
			case <-p.processDone:
				t.Fatal("restored before discovery joined")
			default:
			}
			assertProviderSessionCount(t, c, 1)
			unblock()
			p.restored(0)
		})
	}
}
