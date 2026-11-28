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

// Session orchestration is checked even while app retains later-ticket capabilities.
func TestSessionOrchestrationBoundaries(t *testing.T) {
	for _, path := range []string{"app/session.go", "../internal/usecase/session/session.go", "../internal/usecase/session/route.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "thrasymedes/internal/app" {
				t.Errorf("session orchestration %s must not import %s", path, dep)
			}
		}
	}
}

// Workspace inspection and undo policy may not construct concrete adapters.
// Diff/review and LSP remain explicitly wired transitions for tickets 05/11.
func TestWorkspaceOrchestrationBoundaries(t *testing.T) {
	paths, err := filepath.Glob("usecase/workspace/*.go")
	if err != nil || len(paths) == 0 {
		t.Errorf("workspace use case missing: %v", err)
	}
	paths = append(paths, "app/workspace.go")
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
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "os" || dep == "os/exec" || dep == "syscall" || dep == "unsafe" {
				t.Errorf("workspace orchestration %s must not import %s", path, dep)
			}
		}
	}
	appPaths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	migrated := map[string]bool{
		"DiscoverProject": true, "WorkspaceGitStatus": true,
		"ListWorkspaceCheckpoints": true, "WriteWorkspaceDiff": true,
		"UndoWorkspaceCheckpoint": true,
	}
	for _, path := range appPaths {
		if path == "app/workspace.go" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && migrated[fn.Name.Name] {
				t.Errorf("%s must not restore workspace orchestration outside the guarded facade", path)
			}
		}
	}
}

// Management/probe facades may only expose inward contracts, not select adapters.
func TestProviderOrchestrationBoundaries(t *testing.T) {
	for _, path := range []string{"app/provider_management.go", "usecase/provider/management.go", "usecase/provider/probe.go", "domain/modelroute/routes.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "thrasymedes/internal/app" || dep == "os" || dep == "os/exec" || dep == "syscall" || dep == "unsafe" {
				t.Errorf("provider orchestration %s must not import %s", path, dep)
			}
		}
	}
}

// Migrated resource facades must not conceal concrete loading or storage.
func TestResourceOrchestrationBoundaries(t *testing.T) {
	for _, path := range []string{"app/resources.go", "app/guidance.go", "app/memory.go", "usecase/session/guidance.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || strings.Contains(dep, "/presentation/") || dep == "os" || dep == "os/exec" || dep == "syscall" {
				t.Errorf("resource orchestration %s must not import %s", path, dep)
			}
		}
	}
}

// Workflow policy must move too: a facade may retain aliases and forwarding
// functions, but must not reopen adapters or shadow the inward session methods.
func TestWorkflowOrchestrationBoundaries(t *testing.T) {
	for _, path := range []string{"app/alignment.go", "app/planning.go", "app/workflow.go", "app/ticket_workflow.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			dep, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(dep, "/infrastructure/") || dep == "os" || dep == "os/exec" {
				t.Errorf("workflow facade %s must not import %s", path, dep)
			}
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil {
				t.Errorf("%s: workflow methods must be promoted from the inward session, not shadowed by %s", path, fn.Name.Name)
			}
		}
	}
	for _, name := range []string{"alignment.go", "planning.go", "workflow.go", "ticket_workflow.go"} {
		if _, err := parser.ParseFile(token.NewFileSet(), "usecase/session/"+name, nil, parser.ImportsOnly); err != nil {
			t.Error(err)
		}
	}
}

// Session methods are promoted from the inward core. Checking only the core's
// imports misses a facade method that shadows the core and reopens concrete
// journals or restores a second chat/resume execution path.
func TestChatResumeDoesNotShadowInwardSession(t *testing.T) {
	paths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	migrated := map[string]bool{
		"Close": true, "ID": true, "Route": true, "UnknownOutcomes": true,
		"WorkspacePath": true, "WorkspaceMode": true, "SkippedNPMChecks": true,
		"Turn": true, "TurnAligned": true, "VerifyCodeMode": true,
		"Alignment": true, "ResumeAlignment": true, "RevisePlan": true,
		"ResumeRoute": true, "ResumePlannedTickets": true,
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
			method, ok := decl.(*ast.FuncDecl)
			if !ok || method.Recv == nil || !migrated[method.Name.Name] {
				continue
			}
			receiver := method.Recv.List[0].Type
			if pointer, ok := receiver.(*ast.StarExpr); ok {
				receiver = pointer.X
			}
			if name, ok := receiver.(*ast.Ident); ok && name.Name == "Session" {
				t.Errorf("%s: app.Session.%s shadows the inward chat/resume use case", path, method.Name.Name)
			}
		}
	}
}

// Status has its own facade so execution's explicit ticket-12 transition cannot
// conceal a read-side dependency on concrete storage or provider construction.
func TestDelegationStatusBoundaries(t *testing.T) {
	paths, err := filepath.Glob("usecase/delegation/*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("delegation inspection use case missing: %v", err)
	}
	paths = append(paths, "app/delegation_status.go")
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
				t.Errorf("delegation inspection %s must not import %s", path, dep)
			}
		}
	}
	appPaths, err := filepath.Glob("app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range appPaths {
		if path == "app/delegation_status.go" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if function, ok := decl.(*ast.FuncDecl); ok && (function.Name.Name == "DelegationStatus" || function.Name.Name == "WorkspaceDelegationStatus") {
				t.Errorf("%s must not restore concrete delegation status outside the guarded facade", path)
			}
		}
	}
}
