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

func TestGitOrchestrationBoundaries(t *testing.T) {
	for _, name := range []string{"commit", "push", "pull_request", "git_ports"} {
		for _, layer := range []string{"usecase/session", "app"} {
			if name == "git_ports" && layer == "app" {
				continue
			}
			path := filepath.Join(layer, name+".go")
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Error(err)
				continue
			}
			for _, spec := range file.Imports {
				dep, _ := strconv.Unquote(spec.Path.Value)
				if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "os" || dep == "os/exec" || dep == "syscall" || dep == "thrasymedes/internal/app" {
					t.Errorf("Git policy %s imports %s", path, dep)
				}
			}
			if layer == "app" {
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok {
						continue
					}
					if fn.Recv != nil || len(fn.Body.List) != 1 {
						t.Errorf("%s must only forward %s inward", path, fn.Name.Name)
						continue
					}
					ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
					if !ok || len(ret.Results) != 1 {
						t.Errorf("%s must return inward result", path)
						continue
					}
					call, ok := ret.Results[0].(*ast.CallExpr)
					if !ok {
						t.Errorf("%s must call core", path)
						continue
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						t.Errorf("%s must call core", path)
						continue
					}
					pkg, ok := sel.X.(*ast.Ident)
					if !ok || pkg.Name != "core" {
						t.Errorf("%s must call core", path)
					}
				}
			}
		}
	}
	// Guard all facade files against moving a second Git implementation to an
	// unchecked filename, and forbid journal/gate orchestration in Git adapters.
	migrated := map[string]bool{"CommitProposal": true, "CheckTicketCheckout": true, "VerifyTicketCommit": true, "PushProposal": true, "PreparePullRequest": true, "LegacyPullRequest": true, "publishCommit": true, "pushProposal": true}
	paths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") || path == "app/commit.go" || path == "app/push.go" || path == "app/pull_request.go" {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && migrated[fn.Name.Name] {
				t.Errorf("%s restores Git orchestration %s", path, fn.Name.Name)
			}
		}
	}
	for _, path := range []string{"infrastructure/sessionruntime/commit_git.go", "infrastructure/sessionruntime/push_git.go", "infrastructure/sessionruntime/git.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "RequestGate", "DecideGate", "StartGate", "InvalidateGate", "CommitOutcome", "GateUnknown":
				t.Errorf("Git adapter %s must not own %s policy", path, sel.Sel.Name)
			}
			return true
		})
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
		fields := spec.Type.(*ast.StructType)
		for _, field := range fields.Fields.List {
			for _, name := range field.Names {
				if name.Name == "CommitProposal" || name.Name == "CheckTicketCheckout" || name.Name == "VerifyTicketCommit" {
					t.Errorf("workflow must use inward Git policy, not %s", name.Name)
				}
			}
		}
		return false
	})
}
