//go:build darwin || linux

package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"testing"
)

func TestProviderChatGPTPickerReviewsNonFirstWithoutEffects(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Errorf("unexpected request: %s", r.URL.Path)
			return
		}
		requests.Add(1)
		fmt.Fprint(w, `{"models":[{"slug":"first-model","display_name":"First choice","visibility":"list"},{"slug":"second-model","display_name":"Second choice","visibility":"list"}]}`)
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--model", "original-model", "--workflow", "direct"))
	original := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(original)
	p.keys("/provider\r")
	p.see("Provider route")
	if requests.Load() != 0 {
		t.Fatal("view fetched catalog")
	}
	p.keys("chatgpt\r")
	p.see("First choice")
	p.keys("\x1b[B\r")
	p.see("second-model")
	p.see("Open new session")
	assertProviderSessionCount(t, c, 1)
	if _, after := c.session(original); after != before {
		t.Fatal("review changed journal")
	}
	if _, err := os.Stat(filepath.Join(c.home, ".config", "thras", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("review wrote defaults: %v", err)
	}
	p.keys("\x04")
	p.restored(0)
	if requests.Load() != 1 {
		t.Fatalf("requests=%d", requests.Load())
	}
	assertNoAccountSecrets(t, p)
}
