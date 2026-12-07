//go:build darwin || linux

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// Exercise the production executable entrypoint, replacing only outbound HTTP
// and browser adapters. The transport's drain models resources which outlive a
// cancellation request; it introduces no production environment switch.
func TestSetupPickerDrainProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[1] != "-test.run=^TestSetupPickerDrainProcess$" || os.Args[2] != "--" {
		return
	}
	server := os.Getenv("THRAS_TEST_SERVER")
	os.Exit(entrypointWithBrowser(os.Args[3:], os.Stdout, os.Stderr, pickerDrainTransport{server}, scriptedBrowser))
}

type pickerDrainTransport struct{ server string }

func (tr pickerDrainTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := chatGPTScript(tr.server).RoundTrip(r)
	if r.URL.Path == "/v1/models" && r.Context().Err() != nil {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, tr.server+"/drain", nil)
		drained, drainErr := http.DefaultClient.Do(req)
		if drainErr == nil {
			drained.Body.Close()
		}
	}
	return res, err
}

func TestSetupChatGPTPickerJoinsCancelledDiscoveryBeforeRestore(t *testing.T) {
	for _, action := range []string{"exit", "back then API completion"} {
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
				cmd.Args = append(cmd.Args[:4], "--workflow", "direct")
			})
			p.see("Loading models")
			if action == "exit" {
				p.keys("\x04")
			} else {
				p.keys("\x1b")
				p.see("Select a connection route")
				p.keys("\x1b[B\r")
				p.see("Model ID >")
				p.keys("api-model\r")
				p.see("Complete setup")
				p.keys("\r")
				p.see("Waiting for cancelled model discovery")
				assertSetupHasNoResources(t, c)
				p.keys("\x04")
			}
			select {
			case <-draining:
			case <-time.After(5 * time.Second):
				t.Fatal("transport not draining")
			}
			p.see("Waiting for setup operation before exit")
			select {
			case <-p.processDone:
				t.Fatal("exited before discovery joined")
			default:
			}
			assertSetupHasNoResources(t, c)
			unblock()
			p.restored(0)
			assertSetupHasNoResources(t, c)
		})
	}
}
