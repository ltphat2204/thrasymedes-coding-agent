package internal_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The inspection facade is a public import seam: callers must not acquire
// storage or provider implementations by importing an application capability.
func TestInspectionOrchestrationBoundaries(t *testing.T) {
	for _, name := range []string{"context_budget.go", "compaction.go", "handoff.go", "trace.go"} {
		path := filepath.Join("app", name)
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			value, _ := strconv.Unquote(imp.Path.Value)
			if strings.Contains(value, "/infrastructure/") || value == "os" || value == "path/filepath" {
				t.Errorf("%s imports concrete I/O %s", path, value)
			}
		}
	}
}
