package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Standalone external-tool policy and public values must not hide concrete I/O.
func TestLSPOrchestrationBoundaries(t *testing.T) {
	checkExternalToolBoundaries(t, "lsp", "app/lsp.go")
	paths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "EnableLSP" {
				t.Errorf("%s: agent LSP opt-in must be promoted from the inward session, not shadowed by app", path)
			}
		}
	}
}

func TestMCPOrchestrationBoundaries(t *testing.T) {
	checkExternalToolBoundaries(t, "mcp", "app/mcp.go")
}

func checkExternalToolBoundaries(t *testing.T, capability, facade string) {
	t.Helper()
	paths, err := filepath.Glob("usecase/" + capability + "/*.go")
	if err != nil || len(paths) == 0 {
		t.Errorf("%s use case missing: %v", capability, err)
	}
	paths = append(paths, facade)
	if capability == "lsp" {
		paths = append(paths, "usecase/session/lsp.go")
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "thrasymedes/internal/app" || dep == "os" || dep == "os/exec" || dep == "syscall" || dep == "unsafe" {
				t.Errorf("%s orchestration %s must not import %s", capability, path, dep)
			}
		}
	}
}
