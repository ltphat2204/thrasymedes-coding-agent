//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"regexp"
	"sync/atomic"
	"testing"
)

func TestProviderChatGPTPickerUsesActiveRegistrationNotCurrentPin(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer other-"+planAccess || r.Header.Get("OpenAI-Organization") != "" || r.Header.Get("OpenAI-Project") != "" {
			t.Errorf("wrong request provenance: %s", r.URL.Path)
			return
		}
		requests.Add(1)
		fmt.Fprint(w, `{"models":[{"slug":"active-model","visibility":"list"}]}`)
	})
	loginPlan(t, c, server.URL)
	original := activeProviderAccount(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "chatgpt", "--model", "pinned-model", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	otherServer := planServer(t, "different-subject", nil)
	created := expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "login", "openai", "--new"), 0)
	other := regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(created))
	if other == "" || other == original {
		t.Fatal("requires distinct identities")
	}
	expectExit(t, c.chatGPT(otherServer.URL, "", "", "accounts", "use", "openai", "--account", other), 0)
	p.keys("/provider\r")
	p.see("Provider route")
	p.seeFlow("Active saved ChatGPT account: " + other)
	p.seeFlow("Pinned session account: " + original)
	if requests.Load() != 0 {
		t.Fatal("view made request")
	}
	p.keys("chatgpt\r")
	p.see("> active-model")
	p.keys("\r")
	p.see("Open new session")
	p.keys(openProviderKey)
	next := regexp.MustCompile(`New session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("New session: "))[1]
	p.keys("\x04")
	p.restored(0)
	events, _ := c.session(next)
	pin := events[0]["data"].(obj)
	if len(events) != 1 || pin["account"] != other || pin["model"] != "active-model" {
		t.Fatal("incorrect new pin", pin)
	}
	if _, after := c.session(id); after != before {
		t.Fatal("changed original journal")
	}
	if requests.Load() != 1 {
		t.Fatalf("requests=%d", requests.Load())
	}
	assertNoAccountSecrets(t, p)
}
