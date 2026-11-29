//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestTUIStartupTrustedCustomProduction(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "thras")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body struct{ Model string }
		if r.URL.Path != "/custom/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+customKey || json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "vendor/chosen" {
			t.Error("unexpected fixture route, credential or model")
		}
		customChoice(w, obj{"content": "offline custom reply"}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	launch := func(t *testing.T, c cliFixture, key string, args ...string) *terminal {
		t.Helper()
		browserDir := filepath.Join(c.home, "browser-bin")
		if err := os.MkdirAll(browserDir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"open", "xdg-open"} {
			if err := os.WriteFile(filepath.Join(browserDir, name), []byte("#!/bin/sh\n: > \"$HOME/browser-called\"\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			if _, err := os.Stat(filepath.Join(c.home, "browser-called")); !os.IsNotExist(err) {
				t.Error("custom setup attempted a browser operation", err)
			}
		})
		return startTUI(t, c, "", func(cmd *exec.Cmd) {
			cmd.Path, cmd.Args = bin, append([]string{bin}, args...)
			cmd.Env = append(cmd.Env, "LAB_A_KEY="+key, "OTHER_KEY=offline-alternate-canary", "HTTP_PROXY="+server.URL, "HTTPS_PROXY="+server.URL, "NO_PROXY=127.0.0.1,::1", "ALL_PROXY="+server.URL,
				"PATH="+browserDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		})
	}
	configPath := func(c cliFixture) string { return filepath.Join(c.home, ".config", "thras", "config.yaml") }
	writeConfig := func(t *testing.T, c cliFixture, data string) {
		t.Helper()
		if err := os.WriteFile(configPath(c), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	draft := func(p *terminal) {
		p.see("endpoint:lab-a")
		p.keys("endpoint:lab-a\r")
		p.seeFlow("env:LAB_A_KEY")
		p.see("Account >")
		p.keys("\r")
		p.see("Model ID")
		p.keys("vendor/chosen\r")
		p.see("Complete setup")
	}
	t.Run("explicit custom ignores competing defaults", func(t *testing.T) {
		c := customCLI(t, server.URL)
		original := customConfig(server.URL) + "model: {default_route: custom-a, openai_default: {model: old-api}}\n"
		writeConfig(t, c, original)
		before := requests.Load()
		p := launch(t, c, customKey, "tui", "--endpoint", "lab-a", "--model", "vendor/chosen")
		assertCustomSetupPin(t, c, p, server.URL)
		if data, err := os.ReadFile(configPath(c)); err != nil || string(data) != original || requests.Load() != before {
			t.Fatal("explicit custom startup changed defaults or contacted provider", err)
		}
	})
	t.Run("complete restart and consume", func(t *testing.T) {
		c := customCLI(t, server.URL)
		original := strings.Replace(customConfig(server.URL), "custom-a: {", "custom-a: &retained-route {", 1) +
			"model: {default_route: legacy-pool, openai_default: {model: old-api}, chatgpt_default: {model: old-plan}, custom_default: {model: old-custom}, retained: true}\n" +
			"unrelated: {retained: *retained-route}\n"
		original = strings.Replace(original, "model: {default_route:", "  legacy-pool: {round_robin: [custom-a], authorized: true}\nmodel: {default_route:", 1)
		writeConfig(t, c, original)
		p := launch(t, c, customKey, "tui", "--auto-write")
		p.seeFlow("competing model defaults")
		draft(p)
		assertCustomSetupNoSession(t, c)
		if data, err := os.ReadFile(configPath(c)); err != nil || string(data) != original || requests.Load() != 0 {
			t.Fatal("draft had side effects", err)
		}
		p.keys("\r")
		initialID := assertCustomSetupPin(t, c, p, server.URL)
		data, err := os.ReadFile(configPath(c))
		if err != nil {
			t.Fatal(err)
		}
		var before, after map[string]any
		if yaml.Unmarshal([]byte(original), &before) != nil || yaml.Unmarshal(data, &after) != nil {
			t.Fatal("configuration did not decode")
		}
		for _, k := range []string{"providers", "accounts", "routes", "unrelated"} {
			if !reflect.DeepEqual(before[k], after[k]) {
				t.Fatalf("setup changed %s", k)
			}
		}
		model := after["model"].(map[string]any)
		if strings.Contains(string(data), customKey) || !strings.Contains(string(data), "vendor/chosen") ||
			len(model) != 2 || model["custom_default"] == nil || model["retained"] != true || !strings.Contains(string(data), "*retained-route") {
			t.Fatal("default replacement, unrelated settings, or secret isolation failed")
		}
		p = launch(t, c, customKey)
		if restartID := assertCustomSetupPin(t, c, p, server.URL); restartID == initialID {
			t.Fatal("restart implicitly resumed the earlier session")
		}
		if requests.Load() != 0 {
			t.Fatal("local setup contacted provider")
		}
		cmd := c.cmd("", "run", "--output", "jsonl", "offline instruction")
		cmd.Path, cmd.Args = bin, []string{bin, "run", "--output", "jsonl", "offline instruction"}
		cmd.Env = p.cmd.Env
		if out, err := cmd.Output(); err != nil || !strings.Contains(string(out), "offline custom reply") || requests.Load() != 1 {
			t.Fatal("ordinary CLI did not use saved custom route", err)
		}
	})
	for _, tc := range []struct {
		name, input, expected, key string
		modify                     func(string) string
	}{
		{"missing credential", "endpoint:lab-a", "env:LAB_A_KEY", "", nil},
		{"disabled account", "endpoint:lab-a", "no enabled custom account", customKey, func(s string) string {
			return strings.Replace(s, "gateway-a: {", "gateway-a: {disabled: true, ", 1)
		}},
		{"ambiguous accounts", "endpoint:lab-a", "ambiguous", customKey, func(s string) string {
			return strings.Replace(s, "routes:", "  other: {endpoint: lab-a, credential: 'env:OTHER_KEY'}\nroutes:", 1)
		}},
		{"legacy pool alias", "endpoint:pool", "round_robin pools are not supported", customKey, func(s string) string {
			return s + "  pool: {round_robin: [custom-a], authorized: true}\n"
		}},
		{"untrusted origin", "endpoint:lab-a", "requires a trusted HTTPS or numeric loopback HTTP API base", customKey, func(s string) string {
			return strings.Replace(s, server.URL, "http://other.invalid", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := customCLI(t, server.URL)
			original := customConfig(server.URL)
			if tc.modify != nil {
				original = tc.modify(original)
			}
			writeConfig(t, c, original)
			before := requests.Load()
			p := launch(t, c, tc.key)
			p.keys(tc.input + "\r")
			p.seeFlow(tc.expected)
			p.see("Route >")
			p.see("Composer disabled")
			p.keys("\x04")
			p.restored(0)
			assertCustomSetupNoSession(t, c)
			if data, err := os.ReadFile(configPath(c)); err != nil || string(data) != original || requests.Load() != before {
				t.Fatal("unavailable choice had side effects", err)
			}
		})
	}
	t.Run("credential reference changed before review", func(t *testing.T) {
		c := customCLI(t, server.URL)
		p := launch(t, c, customKey)
		p.keys("endpoint:lab-a\r")
		p.seeFlow("env:LAB_A_KEY")
		p.see("Account >")
		p.keys("\r")
		p.see("Model ID")
		changed := strings.Replace(customConfig(server.URL), "env:LAB_A_KEY", "env:OTHER_KEY", 1)
		writeConfig(t, c, changed)
		p.keys("vendor/chosen\r")
		p.seeFlow("custom credential reference changed")
		p.keys("\r\x04")
		p.restored(0)
		assertCustomSetupNoSession(t, c)
		if data, err := os.ReadFile(configPath(c)); err != nil || string(data) != changed {
			t.Fatal("setup saved an unreviewed connection", err)
		}
	})
	t.Run("save conflict", func(t *testing.T) {
		c := customCLI(t, server.URL)
		before := requests.Load()
		p := launch(t, c, customKey)
		draft(p)
		intervening := customConfig(server.URL) + "concurrent_edit: true\n"
		writeConfig(t, c, intervening)
		p.keys("\r")
		p.seeFlow("user configuration changed")
		p.see("Composer disabled")
		p.keys("\r\r\x04")
		p.restored(0)
		assertCustomSetupNoSession(t, c)
		if data, err := os.ReadFile(configPath(c)); err != nil || string(data) != intervening || requests.Load() != before {
			t.Fatal("save conflict had side effects", err)
		}
	})
}

func assertCustomSetupNoSession(t *testing.T, c cliFixture) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(c.home, "state")); !os.IsNotExist(err) {
		t.Fatal("setup created session resources", err)
	}
}

func assertCustomSetupPin(t *testing.T, c cliFixture, p *terminal, base string) string {
	t.Helper()
	screen := p.see("Session:")
	match := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(screen)
	if len(match) != 2 {
		t.Fatal("missing fresh session ID")
	}
	p.see("per-edit approval")
	p.keys("\x04")
	p.restored(0)
	events, _ := c.session(match[1])
	pin := events[0]["data"].(obj)
	if len(events) != 1 || pin["provider"] != "openai-chat-completions" || pin["endpoint"] != "lab-a "+base+"/custom/v1" || pin["account"] != "gateway-a" || pin["model"] != "vendor/chosen" {
		t.Fatal("wrong session pin or extra effects")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.Contains(p.raw.String(), customKey) {
		t.Fatal("secret appeared in terminal")
	}
	return match[1]
}
