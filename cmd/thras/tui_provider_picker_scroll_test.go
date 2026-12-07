//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProviderChatGPTPickerLongListAndIndependentActions(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Errorf("unexpected request %s", r.URL.Path)
			return
		}
		requests.Add(1)
		models := []map[string]string{{"slug": "hidden-model", "visibility": "hidden"}}
		for i := 0; i < 40; i++ {
			models = append(models, map[string]string{"slug": fmt.Sprintf("model-%02d", i), "display_name": fmt.Sprintf("Choice %02d", i), "visibility": "list"})
		}
		models[1]["display_name"] = "Unsafe " + planAccess + "\x1b[2J"
		json.NewEncoder(w).Encode(map[string]any{"models": models})
	})
	loginPlan(t, c, server.URL)
	p := startTUI(t, c, server.URL, providerTUIArgs("tui", "--provider", "openai", "--model", "original-model", "--auto-write", "--workflow", "direct"))
	id := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("Session: "))[1]
	_, before := c.session(id)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	p.see("> model-00")
	for i := 0; i < 35; i++ {
		p.keys("\x1b[B")
	}
	p.see("> model-35")
	p.resize(48, 12)
	p.see("> model-35")
	p.keys("\r")
	p.see("Open new session")
	p.keys(saveProviderKey)
	p.seeFlow("Default saved; current session unchanged")
	assertProviderSessionCount(t, c, 1)
	path := filepath.Join(c.home, ".config", "thras", "config.yaml")
	saved, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(saved), "model-35") {
		t.Fatalf("wrong default: %s %v", saved, err)
	}
	p.resize(80, 24)
	p.keys("/provider\r")
	p.see("Provider route")
	p.keys("chatgpt\r")
	p.see("> model-00")
	p.keys("\x1b[B\r")
	p.see("Open new session")
	p.keys(openProviderKey)
	next := regexp.MustCompile(`New session: ([a-f0-9]{32})`).FindStringSubmatch(p.see("New session: "))[1]
	p.see("per-edit approval")
	p.keys("\x04")
	p.restored(0)
	events, raw := c.session(next)
	if len(events) != 1 || events[0]["data"].(obj)["model"] != "model-01" {
		t.Fatal("wrong new pin or unsolicited work")
	}
	if _, after := c.session(id); after != before {
		t.Fatal("changed current session")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(saved) {
		t.Fatal("open saved defaults")
	}
	if requests.Load() != 2 {
		t.Fatalf("requests=%d", requests.Load())
	}
	p.mu.Lock()
	output := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(output, "hidden-model") || strings.Contains(output, planAccess) || strings.Contains(raw, planAccess) || strings.Contains(string(saved), planAccess) {
		t.Fatal("unsafe catalog leaked")
	}
	assertNoAccountSecrets(t, p)
}
