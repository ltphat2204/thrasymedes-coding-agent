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

func TestReviewOrchestrationBoundaries(t *testing.T) {
	paths, err := filepath.Glob("usecase/session/review*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("review use cases missing: %v", err)
	}
	paths = append(paths, "app/review.go", "usecase/session/workspace_diff.go", "usecase/session/workflow_ports.go")
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Error(err)
			continue
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "thrasymedes/internal/app" || dep == "os" || dep == "os/exec" || dep == "syscall" || dep == "unsafe" {
				t.Errorf("review orchestration %s must not import %s", path, dep)
			}
		}
	}
	// Do not let a facade quietly regain review orchestration in a different
	// app file or restore whole-use-case callbacks to the workflow ports.
	appPaths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	migrated := map[string]bool{"Review": true, "ShowReview": true, "ShowWorkspaceReview": true, "pinReview": true, "parseReview": true}
	for _, path := range appPaths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !migrated[fn.Name.Name] {
				continue
			}
			if path != "app/review.go" || fn.Recv != nil {
				t.Errorf("%s must not restore %s orchestration", path, fn.Name.Name)
				continue
			}
			if len(fn.Body.List) != 1 {
				t.Errorf("%s must only forward %s inward", path, fn.Name.Name)
				continue
			}
			ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				t.Errorf("%s must return the inward %s result", path, fn.Name.Name)
				continue
			}
			call, ok := ret.Results[0].(*ast.CallExpr)
			if !ok {
				t.Errorf("%s must call inward %s", path, fn.Name.Name)
				continue
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				t.Errorf("%s must call core.%s", path, fn.Name.Name)
				continue
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok || pkg.Name != "core" {
				t.Errorf("%s must call core.%s", path, fn.Name.Name)
			}
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), "usecase/session/workflow_ports.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "WorkflowDependencies" {
			return true
		}
		fields, ok := spec.Type.(*ast.StructType)
		if !ok {
			return false
		}
		for _, field := range fields.Fields.List {
			for _, name := range field.Names {
				if name.Name == "Review" || name.Name == "ShowReview" || name.Name == "PinReviewSource" {
					t.Errorf("workflow must use actual inward review policy, not %s callback", name.Name)
				}
			}
		}
		return false
	})
}
