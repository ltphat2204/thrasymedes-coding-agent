package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Imports cannot detect policy relocated outward or an import-clean facade
// reimplementing lifecycle. Cover every compatibility declaration, not a list
// of historically named files. Adapter preparation/validation remains outside.
func compatibilityViolations(f *ast.File) []string {
	var violations []string
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			valid := d.Recv == nil && d.Body != nil && len(d.Body.List) == 1
			var call *ast.CallExpr
			if valid {
				ret, ok := d.Body.List[0].(*ast.ReturnStmt)
				valid = ok && len(ret.Results) == 1
				if valid {
					call, valid = ret.Results[0].(*ast.CallExpr)
				}
			}
			if valid {
				switch call.Fun.(type) {
				case *ast.SelectorExpr, *ast.Ident:
				default:
					valid = false
				}
				for _, arg := range call.Args {
					ast.Inspect(arg, func(n ast.Node) bool {
						switch n.(type) {
						case *ast.CallExpr, *ast.FuncLit:
							valid = false
						}
						return true
					})
				}
			}
			if !valid {
				violations = append(violations, "compatibility function must only forward: "+d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if typ, ok := spec.(*ast.TypeSpec); ok && !typ.Assign.IsValid() {
					violations = append(violations, "compatibility type must be an inward alias: "+typ.Name.Name)
				}
				if value, ok := spec.(*ast.ValueSpec); ok {
					for _, expr := range value.Values {
						if _, ok := expr.(*ast.SelectorExpr); !ok {
							violations = append(violations, "compatibility value must be an inward alias")
						}
					}
				}
			}
		}
	}
	return violations
}
func TestFinalOrchestrationBoundaries(t *testing.T) {
	forbiddenOutside := map[string]bool{"runChild": true, "pinChildReview": true, "invokeCode": true, "runCode": true, "nestedCall": true, "observeTool": true}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if strings.HasPrefix(filepath.ToSlash(path), "app/") {
			for _, v := range compatibilityViolations(f) {
				t.Errorf("%s: %s", path, v)
			}
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && forbiddenOutside[fn.Name.Name] && !strings.HasPrefix(filepath.ToSlash(path), "usecase/") {
				t.Errorf("%s: coordinator %s belongs inward", path, fn.Name.Name)
			}
			gen, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				typ, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if typ.Name.Name == "Extensions" {
					t.Errorf("%s: whole-session extension must not return", path)
				}
				if typ.Name.Name == "WorkflowDependencies" {
					ast.Inspect(typ.Type, func(n ast.Node) bool {
						if field, ok := n.(*ast.Field); ok {
							for _, name := range field.Names {
								if name.Name == "OpenSession" {
									t.Errorf("%s: workflow must use inward session lifecycle", path)
								}
							}
						}
						return true
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"usecase/session/delegate.go", "usecase/session/manual_compaction.go", "usecase/toolbroker/broker.go", "usecase/toolbroker/code.go", "usecase/toolbroker/hooks.go", "usecase/toolbroker/planning.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		actual := false
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && len(fn.Body.List) > 1 {
				actual = true
			}
		}
		if !actual {
			t.Errorf("%s lacks actual inward policy", path)
		}
	}
}
func TestCompatibilityGuardSensitivity(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		bad          bool
	}{
		{"forward", `package app; import core "thrasymedes/internal/usecase/session"; type Session = core.Session; func Open(c C)(S,error){ return core.Open(c) }`, false},
		{"lifecycle", `package app; func Compact(c C)(R,error){ s:=Open(c); defer s.Close(); return s.Compact() }`, true},
		{"struct-bridge", `package app; type Session struct{ Inner S }`, true},
		{"callback", `package app; func Open(c C)(S,error){ return core.Open(withExtension(c)) }`, true},
		{"method-shadow", `package app; func(s *Session) Turn(c C)(R,error){ return s.Inner.Turn(c) }`, true},
		{"mutable-hook", `package app; var Open = func(c C) S { return S{} }`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), tc.name, tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			v := compatibilityViolations(f)
			if (len(v) > 0) != tc.bad {
				t.Fatalf("bad=%v violations=%v", tc.bad, v)
			}
		})
	}
}
