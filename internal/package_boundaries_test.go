package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ADR 0023 and .scratch/clean-architecture/spec.md define these boundaries.
// Scan production internal/ and cmd/ source, NOT go list's host-selected files:
// build constraints and OS/architecture suffixes must not hide an import edge.
// evals/ is maintainer tooling/fixtures, not the production application tree.
// Imports cannot prove orchestration ownership; retain the capability-specific
// forwarding/shadowing/ownership tests in the other architecture test files.
func TestPackageBoundaries(t *testing.T) {
	result, err := inspectArchitecture("..", "thrasymedes", standardLibraryImport)
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range result.violations {
		t.Error(violation)
	}
	for _, layer := range []string{"domain", "usecase", "infrastructure", "presentation", "composition"} {
		if result.layers[layer] == 0 {
			t.Errorf("architecture source coverage: no production files classified as %s", layer)
		}
	}
}

type architectureScan struct {
	violations []string
	layers     map[string]int
	files      []string
}

// Only the executable package is a composition root, not arbitrary cmd packages
// or internal packages named runtime/services. app, if retained, is application
// code with the same inward and I/O rules as usecase: no filename exemptions.
func architectureLayer(dir string) string {
	if dir == "cmd/thras" {
		return "composition"
	}
	if !strings.HasPrefix(dir, "internal/") {
		return ""
	}
	layer, _, _ := strings.Cut(strings.TrimPrefix(dir, "internal/"), "/")
	switch layer {
	case "domain", "usecase", "infrastructure", "presentation", "app":
		return layer
	}
	return ""
}

func inspectArchitecture(root, module string, standard func(string) bool) (architectureScan, error) {
	result := architectureScan{layers: map[string]int{}}
	for _, tree := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(filename string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" || entry.Name() == "vendor" || strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(filename, ".go") || strings.HasSuffix(filename, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, filename)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			result.files = append(result.files, rel)
			layer := architectureLayer(path.Dir(rel))
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filename, nil, parser.AllErrors)
			if err != nil {
				return fmt.Errorf("architecture source %s: %w", rel, err)
			}
			report := func(pos token.Pos, rule, detail string) {
				result.violations = append(result.violations, fmt.Sprintf("%s:%d: [%s] %s", rel, fset.Position(pos).Line, rule, detail))
			}
			if layer == "" {
				report(file.Package, "classified-production-package", "unclassified production package "+path.Dir(rel))
				return nil
			}
			result.layers[layer]++
			if layer == "composition" && file.Name.Name != "main" {
				report(file.Name.Pos(), "executable-composition-root", "cmd/thras must be package main")
			}
			inward := layer == "domain" || layer == "usecase" || layer == "app"
			bindings := map[string]string{}
			for _, imp := range file.Imports {
				dep, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				if rule := architectureImportRule(module, rel, layer, dep, standard); rule != "" {
					report(imp.Pos(), rule, layer+" must not import "+dep)
				}
				if !inward {
					continue
				}
				if dep == "os/exec" || dep == "os/signal" || dep == "os/user" || dep == "syscall" {
					report(imp.Pos(), "inward-no-concrete-io", "leave process/OS capabilities in infrastructure: "+dep)
					continue
				}
				name := path.Base(dep)
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if hasConcreteIO(dep) && name == "." {
					// Fail closed for a dot-imported I/O namespace; unqualified
					// names cannot be attributed reliably without type checking.
					report(imp.Pos(), "inward-no-concrete-io", "cannot isolate concrete I/O symbols in dot import "+dep)
				}
				bindings[name] = dep
			}
			if inward {
				ast.Inspect(file, func(node ast.Node) bool {
					sel, ok := node.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					qualifier, ok := sel.X.(*ast.Ident)
					if !ok || qualifier.Obj != nil { // not a reference to an imported package
						return true
					}
					dep := bindings[qualifier.Name]
					if concreteIOSymbol(dep, sel.Sel.Name) {
						report(sel.Pos(), "inward-no-concrete-io", "leave concrete I/O in infrastructure: "+dep+"."+sel.Sel.Name)
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			return result, err
		}
	}
	sort.Strings(result.violations)
	return result, nil
}

func architectureImportRule(module, filename, layer, dep string, standard func(string) bool) string {
	if strings.HasPrefix(dep, ".") || strings.HasPrefix(dep, "/") || path.Clean(dep) != dep {
		return "classified-import-target"
	}
	if strings.HasPrefix(dep, module+"/") || dep == module {
		local := strings.TrimPrefix(dep, module+"/")
		target := architectureLayer(local)
		if target == "" {
			return "classified-import-target"
		}
		allowed := false
		switch layer {
		case "domain":
			allowed = target == "domain"
		case "usecase":
			allowed = target == "domain" || target == "usecase"
		case "app":
			allowed = target == "domain" || target == "usecase" || target == "app"
		case "presentation":
			// app is NOT an exemption: all its production files are checked
			// above under exactly the same inward rules as application code.
			allowed = target == "domain" || target == "usecase" || target == "app" || target == "presentation"
		case "infrastructure":
			allowed = target == "domain" || target == "usecase" || target == "infrastructure"
		case "composition":
			allowed = true
		}
		if !allowed {
			return "inward-import-direction"
		}
		return ""
	}
	if standard(dep) || layer == "infrastructure" || layer == "composition" {
		return ""
	}
	// Terminal toolkit imports stay in the TUI presentation package, not in
	// domain/application or every presentation package. Keep the list explicit.
	if layer == "presentation" && path.Dir(filename) == "internal/presentation/tui" {
		switch dep {
		case "github.com/charmbracelet/bubbletea", "github.com/charmbracelet/bubbles/textinput",
			"github.com/charmbracelet/bubbles/viewport", "github.com/charmbracelet/x/ansi":
			return ""
		}
	}
	// Only the production TUI terminal adapter checks descriptors and size.
	if dep == "golang.org/x/term" && filename == "internal/presentation/tui/run.go" {
		return ""
	}
	// Do not grant every presentation package arbitrary unix access.
	if dep == "golang.org/x/sys/unix" && terminalSource(filename) {
		return ""
	}
	return "no-external-dependency"
}

func terminalSource(filename string) bool {
	switch filename {
	case "internal/presentation/cli/approval.go", "internal/presentation/cli/chat.go",
		"internal/presentation/cli/terminal_darwin.go", "internal/presentation/cli/terminal_linux.go":
		return true
	}
	return false
}

// Look up the toolchain's source tree, rather than assuming a dotless import is
// standard or asking host-only go list. This also recognizes platform-only stdlib
// packages. Never treat a missing external package as implicitly standard.
func standardLibraryImport(dep string) bool {
	if dep == "C" || dep == "." || path.Clean(dep) != dep || strings.HasPrefix(dep, "/") || strings.HasPrefix(dep, "../") {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(runtime.GOROOT(), "src", filepath.FromSlash(dep)))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			return true
		}
	}
	return false
}

func hasConcreteIO(dep string) bool {
	switch dep {
	case "os", "io/ioutil", "path/filepath", "net", "net/http", "net/rpc", "plugin":
		return true
	}
	return false
}

// Interface/value contracts such as io.Reader, fs.FS, http.RoundTripper,
// and pure path operations are valid inward dependencies. io/fs operations on
// injected FS values do not select the OS filesystem. Reject concrete I/O
// entry points (including taking a function value), not all stdlib imports or
// method names on consumer-owned ports. os pure values are allowed explicitly;
// its remaining API exposes process state, descriptors or filesystem effects.
func concreteIOSymbol(dep, name string) bool {
	switch dep {
	case "os":
		switch name {
		case "FileMode", "FileInfo", "DirEntry", "PathError", "LinkError", "SyscallError", "Signal",
			"ErrInvalid", "ErrPermission", "ErrExist", "ErrNotExist", "ErrClosed", "ErrNoDeadline", "ErrDeadlineExceeded",
			"IsExist", "IsNotExist", "IsPermission", "IsTimeout", "NewSyscallError", "SameFile", "IsPathSeparator", "Expand",
			"PathSeparator", "PathListSeparator", "DevNull", "Interrupt", "Kill",
			"O_RDONLY", "O_WRONLY", "O_RDWR", "O_APPEND", "O_CREATE", "O_EXCL", "O_SYNC", "O_TRUNC", "SEEK_SET", "SEEK_CUR", "SEEK_END",
			"ModeDir", "ModeAppend", "ModeExclusive", "ModeTemporary", "ModeSymlink", "ModeDevice", "ModeNamedPipe", "ModeSocket", "ModeSetuid", "ModeSetgid", "ModeCharDevice", "ModeSticky", "ModeIrregular", "ModeType", "ModePerm":
			return false
		}
		return true
	case "io/ioutil":
		return name != "ReadAll" && name != "NopCloser"
	case "path/filepath":
		return name == "Abs" || name == "EvalSymlinks" || name == "Glob" || name == "Walk" || name == "WalkDir"
	case "net":
		switch name {
		case "Dial", "DialTimeout", "DialIP", "DialTCP", "DialUDP", "DialUnix", "Dialer", "Resolver", "DefaultResolver",
			"Listen", "ListenIP", "ListenTCP", "ListenUDP", "ListenUnix", "ListenUnixgram", "ListenPacket", "ListenConfig",
			"LookupAddr", "LookupCNAME", "LookupHost", "LookupIP", "LookupMX", "LookupNS", "LookupPort", "LookupSRV", "LookupTXT", "InterfaceAddrs", "InterfaceByIndex", "InterfaceByName", "Interfaces":
			return true
		}
	case "net/http":
		switch name {
		case "Client", "Server", "Transport", "DefaultClient", "DefaultTransport", "DefaultServeMux",
			"Get", "Head", "Post", "PostForm", "Serve", "ServeTLS", "ListenAndServe", "ListenAndServeTLS",
			"Handle", "HandleFunc", "ServeFile", "ServeFileFS", "ServeContent", "FileServer", "FileServerFS", "Dir":
			return true
		}
	case "net/rpc":
		return name == "Dial" || name == "DialHTTP" || name == "DialHTTPPath" || name == "Accept" || name == "DefaultServer"
	case "plugin":
		return name == "Open"
	}
	return false
}
