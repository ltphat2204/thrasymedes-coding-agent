package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCLIReadsAndResumesLegacyJournal(t *testing.T) {
	const id = "3ce0172ea326062f8a89b14e6c369382"
	c := newCLI(t)
	workspace, err := filepath.EvalSymlinks(c.workspace)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	identity := info.Sys().(*syscall.Stat_t)
	fixture, err := os.ReadFile("testdata/legacy-session-v1.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	path, _ := json.Marshal(workspace)
	legacy := strings.NewReplacer(`"WORKSPACE_PLACEHOLDER"`, string(path), `"device":0`, fmt.Sprintf(`"device":%d`, identity.Dev), `"inode":0`, fmt.Sprintf(`"inode":%d`, identity.Ino)).Replace(string(fixture))
	state := filepath.Join(c.home, "state", "thras", "sessions", id)
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "session.jsonl"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := c.cmd("", "context", "--explain", id).CombinedOutput(); err != nil {
		t.Fatalf("inspect legacy session: %v\n%s", err, out)
	}
	if out, err := c.cmd("", "resume", "--model", "not-the-pinned-model", id).CombinedOutput(); err == nil || !strings.Contains(string(out), "session model route differs") {
		t.Fatalf("resume accepted an override: %v\n%s", err, out)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		for _, want := range []string{`"model":"gpt-4.1-mini"`, "Legacy question", "legacy reply", "Fresh instruction"} {
			if !strings.Contains(body, want) {
				t.Errorf("resume request lost %q: %s", want, body)
			}
		}
		answer(w, "resumed", nil)
	}))
	defer server.Close()
	cmd := c.cmd(server.URL, "resume", "--non-interactive", id)
	cmd.Stdin = strings.NewReader("Fresh instruction\n")
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "resumed") {
		t.Fatalf("resume legacy session: %v\n%s", err, out)
	}
	_, journal := c.session(id)
	if !strings.HasPrefix(journal, legacy) || len(journal) <= len(legacy) {
		t.Fatal("resume did not append to the unmodified legacy journal")
	}
}
