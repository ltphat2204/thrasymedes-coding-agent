package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/sessionruntime"
)

// The same public API used by CLI works without a terminal, retains the exact
// current directory, and announces trust before any real server can launch.
func TestLSPAPIExactDirectoryAnnouncementAndCancellation(t *testing.T) {
	c := newCLI(t)
	c.file(".git/HEAD", "ref: refs/heads/main\n")
	c.file("package.json", `{ "name": "enclosing-project" }`)
	c.file("nested/pkg/a.ts", "export const value = 1;\n")
	bin, pid := fakeLSP(t, c, "ready")
	launcher := filepath.Join(bin, "typescript-language-server")
	script, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	announced := filepath.Join(c.home, "announced")
	// Fail the actual process if the caller has not announced trust yet.
	script = []byte(strings.Replace(string(script), "#!/bin/sh\n", "#!/bin/sh\n[ -f '"+announced+"' ] || exit 89\n", 1))
	if err := os.WriteFile(launcher, script, 0700); err != nil {
		t.Fatal(err)
	}
	// The launcher becomes available only during announcement, so enabling
	// (which resolves the trusted launcher) must also happen after this callback.
	t.Setenv("PATH", t.TempDir())
	t.Chdir(filepath.Join(c.workspace, "nested"))
	deps := sessionruntime.LSPDependencies()
	query := app.LSPRequest{Operation: app.LSPDocumentSymbols, Path: "pkg/a.ts"}
	result, err := app.QueryWorkspaceLSP(t.Context(), app.WorkspaceRequest{}, query, true, func() {
		if _, err := os.Stat(pid); !os.IsNotExist(err) {
			t.Fatalf("server launched before trust announcement: %v", err)
		}
		if err := os.WriteFile(announced, []byte("trust announced"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
	}, deps)
	if err != nil || len(result.Items) != 1 || result.Items[0].Path != "pkg/a.ts" || result.Items[0].Name != "value" {
		t.Fatalf("exact-directory query = %+v, %v", result, err)
	}
	assertLSPExited(t, pid)
	if err := os.Remove(pid); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, err := app.QueryWorkspaceLSP(ctx, app.WorkspaceRequest{}, query, true, cancel, deps); err == nil {
		t.Fatal("cancelled announcement enabled LSP")
	}
	if _, err := os.Stat(pid); !os.IsNotExist(err) {
		t.Fatalf("cancelled announcement launched a server: %v", err)
	}
	if _, err := app.QueryWorkspaceLSP(t.Context(), app.WorkspaceRequest{Workspace: filepath.Join(c.workspace, "missing")}, query, true, func() {
		t.Fatal("invalid workspace announced trust")
	}, deps); err == nil {
		t.Fatal("invalid workspace accepted")
	}
}
