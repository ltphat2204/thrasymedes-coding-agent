package internal_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Each fixture is parsed, not compiled, so violations can live behind tags for
// another platform or an impossible build expression. No repository mutation,
// subprocess, provider, network, or expensive whole-suite run is needed.
func TestPackageBoundaryGuardSensitivity(t *testing.T) {
	tests := []struct {
		name, filename, source, rule, detail string
	}{
		{"app infrastructure", "internal/app/new_capability.go", `package app
import "thrasymedes/internal/infrastructure/sessionruntime"
`, "inward-import-direction", "thrasymedes/internal/infrastructure/sessionruntime"},
		{"facade public alias", "internal/app/alias.go", `package app
import concrete "thrasymedes/internal/infrastructure/session"
type Receipt = concrete.Gate
`, "inward-import-direction", "thrasymedes/internal/infrastructure/session"},
		{"facade public constant", "internal/app/mode.go", `package app
import concrete "thrasymedes/internal/infrastructure/session"
const Mode = concrete.WorkspaceModeWorktree
`, "inward-import-direction", "thrasymedes/internal/infrastructure/session"},
		{"app presentation", "internal/app/terminal.go", `package app
import "thrasymedes/internal/presentation/cli"
`, "inward-import-direction", "thrasymedes/internal/presentation/cli"},
		{"unknown internal root", "internal/services/hidden.go", `package services`, "classified-production-package", "internal/services"},
		{"unknown internal root without imports", "internal/runtime/nested/hidden.go", `package nested`, "classified-production-package", "internal/runtime/nested"},
		{"unknown imported root", "internal/usecase/new/hidden.go", `package new
import "thrasymedes/internal/services"
`, "classified-import-target", "thrasymedes/internal/services"},
		{"new cmd is not automatically wiring", "cmd/hidden/main.go", `package main`, "classified-production-package", "cmd/hidden"},
		{"root must be executable", "cmd/thras/wiring.go", `package library`, "executable-composition-root", "package main"},
		{"domain external", "internal/domain/new/rules.go", `package new
import "example.com/types"
`, "no-external-dependency", "example.com/types"},
		{"dotless is not necessarily stdlib", "internal/domain/new/rules.go", `package new
import "notstdlib"
`, "no-external-dependency", "notstdlib"},
		{"domain application", "internal/domain/new/rules.go", `package new
import "thrasymedes/internal/usecase/session"
`, "inward-import-direction", "thrasymedes/internal/usecase/session"},
		{"usecase infrastructure", "internal/usecase/new/logic.go", `package new
import "thrasymedes/internal/infrastructure/broker"
`, "inward-import-direction", "thrasymedes/internal/infrastructure/broker"},
		{"usecase presentation", "internal/usecase/new/logic.go", `package new
import "thrasymedes/internal/presentation/cli"
`, "inward-import-direction", "thrasymedes/internal/presentation/cli"},
		{"usecase facade bypass", "internal/usecase/new/logic.go", `package new
import "thrasymedes/internal/app"
`, "inward-import-direction", "thrasymedes/internal/app"},
		{"infra facade bypass", "internal/infrastructure/new/io.go", `package new
import "thrasymedes/internal/app"
`, "inward-import-direction", "thrasymedes/internal/app"},
		{"infra presentation", "internal/infrastructure/new/io.go", `package new
import "thrasymedes/internal/presentation/cli"
`, "inward-import-direction", "thrasymedes/internal/presentation/cli"},
		{"relative import cannot evade classification", "internal/infrastructure/new/io.go", `package new
import "../../presentation/cli"
`, "classified-import-target", "../../presentation/cli"},
		{"presentation concrete constructor", "internal/presentation/new/view.go", `package new
import concrete "thrasymedes/internal/infrastructure/sessionruntime"
var dependencies = concrete.Dependencies()
`, "inward-import-direction", "thrasymedes/internal/infrastructure/sessionruntime"},
		{"unix exception is not package wide", "internal/presentation/cli/business.go", `package cli
import "golang.org/x/sys/unix"
`, "no-external-dependency", "golang.org/x/sys/unix"},
		{"unix exception is not presentation wide", "internal/presentation/tui/approval.go", `package tui
import "golang.org/x/sys/unix"
`, "no-external-dependency", "golang.org/x/sys/unix"},
		{"term exception is not package wide", "internal/presentation/tui/model.go", `package tui
import "golang.org/x/term"
`, "no-external-dependency", "golang.org/x/term"},
		{"term stays out of usecases", "internal/usecase/new/terminal.go", `package new
import "golang.org/x/term"
`, "no-external-dependency", "golang.org/x/term"},
		{"toolkit stays out of usecases", "internal/usecase/new/view.go", `package new
import "github.com/charmbracelet/bubbletea"
`, "no-external-dependency", "github.com/charmbracelet/bubbletea"},
		{"toolkit stays out of app", "internal/app/view.go", `package app
import "github.com/charmbracelet/bubbles/viewport"
`, "no-external-dependency", "github.com/charmbracelet/bubbles/viewport"},
		{"toolkit exception is not presentation wide", "internal/presentation/cli/view.go", `package cli
import "github.com/charmbracelet/bubbletea"
`, "no-external-dependency", "github.com/charmbracelet/bubbletea"},
		{"toolkit exception is not vendor wide", "internal/presentation/tui/view.go", `package tui
import "github.com/charmbracelet/other"
`, "no-external-dependency", "github.com/charmbracelet/other"},
		{"new usecase subprocess", "internal/usecase/new/process.go", `package new
import runner "os/exec"
var run = runner.CommandContext
`, "inward-no-concrete-io", "os/exec"},
		{"app filesystem", "internal/app/new/io.go", `package new
import disk "os"
var read = disk.ReadFile
`, "inward-no-concrete-io", "os.ReadFile"},
		{"app process signal handling", "internal/app/new/signals.go", `package new
import "os/signal"
var notify = signal.Notify
`, "inward-no-concrete-io", "os/signal"},
		{"app legacy filesystem", "internal/app/new/io.go", `package new
import "io/ioutil"
var read = ioutil.ReadFile
`, "inward-no-concrete-io", "io/ioutil.ReadFile"},
		{"domain OS state", "internal/domain/new/rules.go", `package new
import "os"
var environment = os.Getenv
`, "inward-no-concrete-io", "os.Getenv"},
		{"domain syscall", "internal/domain/new/rules.go", `package new
import "syscall"
`, "inward-no-concrete-io", "syscall"},
		{"tagged platform violation", "internal/usecase/new/hidden_windows.go", `//go:build windows && architecture_guard_fixture

package new
import "thrasymedes/internal/infrastructure/broker"
`, "inward-import-direction", "thrasymedes/internal/infrastructure/broker"},
		{"tagged app OS violation", "internal/app/hidden_plan9.go", `//go:build plan9 && architecture_guard_fixture

package app
import "os"
var remove = os.RemoveAll
`, "inward-no-concrete-io", "os.RemoveAll"},
		{"filesystem hidden behind stdlib path", "internal/usecase/new/io.go", `package new
import p "path/filepath"
var walk = p.WalkDir
`, "inward-no-concrete-io", "path/filepath.WalkDir"},
		{"HTTP concrete default", "internal/usecase/new/io.go", `package new
import h "net/http"
var client = h.DefaultClient
`, "inward-no-concrete-io", "net/http.DefaultClient"},
		{"network concrete dialer", "internal/usecase/new/io.go", `package new
import "net"
var dial = net.Dial
`, "inward-no-concrete-io", "net.Dial"},
		{"dot imported IO cannot hide calls", "internal/app/io.go", `package app
import . "os"
var read = ReadFile
`, "inward-no-concrete-io", "dot import os"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := architectureFixture(t, map[string]string{test.filename: test.source})
			result, err := inspectArchitecture(root, "thrasymedes", standardLibraryImport)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.violations) != 1 {
				t.Fatalf("want exactly one violation, got %v", result.violations)
			}
			violation := result.violations[0]
			if !strings.HasPrefix(violation, test.filename+":") || !strings.Contains(violation, "["+test.rule+"]") || !strings.Contains(violation, test.detail) {
				t.Fatalf("want precise source, rule %s and detail %q, got %s", test.rule, test.detail, violation)
			}
		})
	}
}

func TestPackageBoundaryGuardAcceptsInwardDependencies(t *testing.T) {
	root := architectureFixture(t, map[string]string{
		"internal/presentation/tui/screen.go": `package tui
import (
 "github.com/charmbracelet/bubbletea"
 "github.com/charmbracelet/bubbles/textinput"
 "github.com/charmbracelet/bubbles/viewport"
 "github.com/charmbracelet/x/ansi"
)
`,
		"internal/presentation/tui/run.go": `package tui
import "golang.org/x/term"
`,
		"internal/domain/value/value.go": `package value
import ("io"; "io/fs"; "io/ioutil"; "net/url"; "path/filepath"; "os")
type Input = io.Reader
type Mode = fs.FileMode
var readPort = fs.ReadFile
var readStream = ioutil.ReadAll
var parse = url.Parse
var join = filepath.Join
var missing = os.ErrNotExist
var expand = os.Expand
`,
		"internal/usecase/new/ports.go": `package new
import ("context"; "net/http"; "thrasymedes/internal/domain/value")
type Transport = http.RoundTripper
var _ context.Context
var _ value.Input
`,
		"internal/usecase/new/shadow.go": `package new
import "os"
var missing = os.ErrNotExist
func throughPort(os interface{ ReadFile() }) { os.ReadFile() }
`,
		"internal/app/facade.go": `package app
import "thrasymedes/internal/usecase/new"
type Transport = new.Transport
`,
		"internal/presentation/new/view.go": `package new
import ("thrasymedes/internal/usecase/new"; "thrasymedes/internal/app")
`,
		// Infrastructure implementing usecase-owned ports is an essential,
		// valid direction, not a new policy engine or an import violation.
		"internal/infrastructure/new/io.go": `package new
import ("os"; "os/exec"; "example.com/sdk"; "thrasymedes/internal/usecase/new"; "thrasymedes/internal/domain/value")
`,
		"cmd/thras/main.go": `package main
import ("os"; "os/signal"; "thrasymedes/internal/infrastructure/new"; "thrasymedes/internal/presentation/new")
`,
		"internal/presentation/cli/terminal_darwin.go": `//go:build darwin

package cli
import "golang.org/x/sys/unix"
`,
		"internal/presentation/cli/approval.go": `package cli
import "golang.org/x/sys/unix"
`,
		"internal/usecase/new/ports_test.go":         `not parsed: tests can use concrete dependencies`,
		"internal/usecase/new/testdata/forbidden.go": `not parsed: fixture, not production`,
	})
	result, err := inspectArchitecture(root, "thrasymedes", standardLibraryImport)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.violations) != 0 {
		t.Fatalf("valid inward contracts/root wiring rejected: %v", result.violations)
	}
	if len(result.files) != 11 || result.layers["app"] != 1 || result.layers["composition"] != 1 {
		t.Fatalf("unexpected production coverage: files=%v layers=%v", result.files, result.layers)
	}
}

func TestPackageBoundaryGuardDeterministicAndFailClosed(t *testing.T) {
	root := architectureFixture(t, map[string]string{
		"internal/app/z.go": "package app\nimport \"thrasymedes/internal/infrastructure/z\"\n",
		"internal/app/a.go": "package app\nimport \"thrasymedes/internal/infrastructure/a\"\n",
	})
	first, err := inspectArchitecture(root, "thrasymedes", standardLibraryImport)
	if err != nil {
		t.Fatal(err)
	}
	second, err := inspectArchitecture(root, "thrasymedes", standardLibraryImport)
	if err != nil || !reflect.DeepEqual(first, second) || len(first.violations) != 2 {
		t.Fatalf("non-deterministic or incomplete violations: first=%v second=%v err=%v", first, second, err)
	}
	if !strings.HasPrefix(first.violations[0], "internal/app/a.go:2:") {
		t.Fatalf("want sorted source+line diagnostics, got %v", first.violations)
	}
	if err := os.WriteFile(filepath.Join(root, "internal/app/broken_windows.go"), []byte("//go:build windows\n\npackage app\nimport ("), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectArchitecture(root, "thrasymedes", standardLibraryImport); err == nil || !strings.Contains(err.Error(), "broken_windows.go") {
		t.Fatalf("invalid tagged source must fail closed, got %v", err)
	}
}

func architectureFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"internal", "cmd"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range files {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
