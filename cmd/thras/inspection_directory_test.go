package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalInspectionRequiresExactSessionDirectory(t *testing.T) {
	c := newCLI(t)
	worktreeGit(t, c.workspace, "init", "-q")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "Completed source turn", nil)
	}))
	defer server.Close()
	output, err := c.cmd(server.URL, "run", "--workflow", "direct", "--output", "jsonl", "Original task").Output()
	if err != nil {
		t.Fatalf("source: %v: %s", err, output)
	}
	id := records(t, string(output))[0]["session_id"].(string)
	_, before := c.session(id)
	child := filepath.Join(c.workspace, "child")
	if err = os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"context", "--explain", id},
		{"handoff", "save", "--decisions", "Keep interface", "--next", "Add coverage", id},
	} {
		command := c.cmd("", args...)
		command.Dir = child
		output, err = command.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "workspace differs") {
			t.Errorf("inspection silently selected enclosing workspace: %v: %s", err, output)
		}
	}
	if _, after := c.session(id); after != before {
		t.Fatal("wrong-directory inspection appended to source journal")
	}
}
