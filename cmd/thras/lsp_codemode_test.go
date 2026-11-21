//go:build darwin && cgo

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLSPCannotRunInCodeMode(t *testing.T) {
	for _, mode := range []string{"plain", "direct", "worktree"} {
		t.Run(mode, func(t *testing.T) { assertNestedToolsDenied(t, mode) })
	}
}

func assertNestedToolsDenied(t *testing.T, mode string) {
	c := newCLI(t)
	gitBacked := mode != "plain"
	want := "tool denied in Code Mode"
	calls := 1
	source := `return tools.invoke("lsp_diagnostics", {path: "pkg/a.ts"}).error;`
	args := []string{"run", "--enable-lsp", "--output", "jsonl"}
	if gitBacked {
		c, _ = worktreeFixture(t)
		worktreeGit(t, c.workspace, "commit", "--allow-empty", "-qm", "baseline")
		want = "Git approval boundary"
		calls = 3
		args = append(args, "--workspace", mode)
		source = `return [tools.invoke("lsp_diagnostics", {path: "pkg/a.ts"}).error,
			tools.invoke("run_project_check", {}).error,
			tools.invoke("mcp_call", {server: "fixture", tool: "echo", arguments: {}}).error].join("\n");`
	}
	c.file("pkg/a.ts", "const value = 1;\n")
	bin, pid := fakeLSP(t, c, "ready")
	var rounds atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			if !offeredCode(t, body) || strings.Contains(body, `"name":"lsp_diagnostics"`) == gitBacked {
				t.Error("expected Code Mode, with direct LSP offered only in plain directories")
			}
			complete(w, []obj{scriptCall("lsp-nested", obj{"source": source})}, nil)
		case 2:
			result := toolResults(t, body)["lsp-nested"].(obj)
			if content, _ := result["content"].(string); strings.Count(content, want) != calls {
				t.Errorf("nested LSP did not report the refusal: %v", result)
			}
			answer(w, "nested LSP refused", nil)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	out := expectExit(t, lspTestEnv(c.cmd(srv.URL, append(args, "Try nested tools")...), bin), 0)
	finishedSession(t, out, "nested LSP refused")
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatalf("nested LSP launched a server: %v", err)
	}
}
