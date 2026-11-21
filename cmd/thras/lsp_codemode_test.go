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
	c := newCLI(t)
	c.file("pkg/a.ts", "const value = 1;\n")
	bin, pid := fakeLSP(t, c, "ready")
	var rounds atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		switch rounds.Add(1) {
		case 1:
			if !offeredCode(t, body) || !strings.Contains(body, `"name":"lsp_diagnostics"`) {
				t.Error("requires direct LSP and Code Mode offers")
			}
			complete(w, []obj{scriptCall("lsp-nested", obj{"source": `const result = tools.invoke("lsp_diagnostics", {path: "pkg/a.ts"}); return result.error;`})}, nil)
		case 2:
			result := toolResults(t, body)["lsp-nested"].(obj)
			if result["content"] != "tool denied in Code Mode" {
				t.Errorf("nested LSP did not report the refusal: %v", result)
			}
			answer(w, "nested LSP refused", nil)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	out := expectExit(t, lspTestEnv(c.cmd(srv.URL, "run", "--enable-lsp", "--output", "jsonl", "Try a nested LSP call"), bin), 0)
	finishedSession(t, out, "nested LSP refused")
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatalf("nested LSP launched a server: %v", err)
	}
}
