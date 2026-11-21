package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestM5HistoricalPreferencesCLI(t *testing.T) {
	c := newCLI(t)
	const private = "private preference body never journaled"
	write := func(body string) {
		c.file(".thras/preferences.yaml", "schema: thras.preferences/v1\npreferences:\n"+body)
	}
	longScope := strings.Repeat("界", 160)
	applied := "- id: " + testKey + "\n  text: " + private + "\n  scope: {languages: [go, " + testKey + ", " + longScope + "], paths: [src]}\n"
	write(applied + applied + "- id: rejected\n  text: private rejected body\n  check_timeout: 10m\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "done", nil)
	}))
	defer srv.Close()
	out := expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", "--pref-language", "go", "--pref-path", "src/main.go", "hello"), 0)
	id := finishedSession(t, out, "done")
	explain := func() []byte { return expectExit(t, c.cmd("", "prefs", "explain", "--session", id), 0) }
	_, before := c.session(id)
	first := explain()
	if bytes.Contains(first, []byte(c.workspace)) || !bytes.Contains(first, []byte(`"source": ".thras/preferences.yaml"`)) {
		t.Fatalf("expected a logical source label without the checkout path: %s", first)
	}
	live := expectExit(t, c.cmd("", "prefs", "explain", "--language", "go", "--path", "src/main.go"), 0)
	if !bytes.Contains(live, []byte("duplicate of an applied preference")) {
		t.Fatalf("current explanation missed the omitted duplicate: %s", live)
	}
	for _, value := range []string{"[REDACTED]", "UNSATISFIABLE", "src/main.go", "preferences.yaml", "exceeds hard broker cap", "preference_pins", "duplicate of an applied preference", strings.Repeat("界", 42) + "…"} {
		if !bytes.Contains(first, []byte(value)) {
			t.Errorf("missing %q: %s", value, first)
		}
	}
	for _, value := range []string{testKey, private, "private rejected body", longScope} {
		if bytes.Contains(first, []byte(value)) || strings.Contains(before, value) {
			t.Errorf("leaked %q", value)
		}
	}
	c.file(".thras/preferences.yaml", "invalid YAML [")
	if got := explain(); !bytes.Equal(first, got) {
		t.Fatalf("history depended on live preferences: %s", got)
	}
	other := c.cmd("", "prefs", "explain", "--session", id)
	other.Dir = t.TempDir()
	expectExit(t, other, 1)
	expectExit(t, c.cmd("", "prefs", "explain", "--session", id, "--language", "go"), 2)
	expectExit(t, c.cmd("", "prefs", "explain", "--session="), 2)
	_, unchanged := c.session(id)
	if unchanged != before {
		t.Fatal("inspection modified the journal")
	}
	write("- id: replacement\n  text: new private preference\n")
	resume := c.cmd(srv.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("follow up\n")
	expectExit(t, resume, 0)
	second := explain()
	if !bytes.Contains(second, []byte("replacement")) || bytes.Contains(second, []byte("rejected")) {
		t.Fatalf("did not return latest evaluation: %s", second)
	}
	records, _ := c.session(id)
	var starts []obj
	for _, event := range records {
		if event["type"] == "task.started" {
			starts = append(starts, event["data"].(obj))
		}
	}
	if len(starts) != 2 {
		t.Fatalf("wanted two turns: %v", starts)
	}
	hashes := func(data []byte) string {
		t.Helper()
		var result struct {
			Pins []struct{ SHA256 string } `json:"preference_pins"`
		}
		if err := json.Unmarshal(data, &result); err != nil || len(result.Pins) != 1 || len(result.Pins[0].SHA256) != 64 {
			t.Fatalf("missing applied hash: %v, %s", err, data)
		}
		return result.Pins[0].SHA256
	}
	original, _ := json.Marshal(starts[0])
	if hashes(original) != hashes(first) || hashes(first) == hashes(second) {
		t.Fatal("historical hashes did not match journaled applications")
	}
	// Simulate a journal from before decisions were captured, with pins only.
	var legacy bytes.Buffer
	for _, event := range records {
		if event["type"] == "task.started" {
			delete(event["data"].(obj), "preference_evaluation")
		}
		if err := json.NewEncoder(&legacy).Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	journal := filepath.Join(c.home, "state", "thras", "sessions", id, "session.jsonl")
	if err := os.WriteFile(journal, legacy.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if got := explain(); !bytes.Contains(got, []byte("legacy")) || hashes(got) != hashes(second) || bytes.Contains(got, []byte(`"decisions"`)) {
		t.Fatalf("legacy report should provide only recorded pins, not decisions: %s", got)
	}
	if err := os.WriteFile(journal, legacy.Bytes()[:bytes.IndexByte(legacy.Bytes(), '\n')+1], 0600); err != nil {
		t.Fatal(err)
	}
	if got := explain(); !bytes.Contains(got, []byte(`"not_evaluated"`)) || bytes.Contains(got, []byte(`"decisions"`)) {
		t.Fatalf("session with no task starts should not claim an evaluation: %s", got)
	}
}
