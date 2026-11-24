package internal_test

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
)

func TestPackageBoundaries(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-json", "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		var failure *exec.ExitError
		if errors.As(err, &failure) {
			t.Fatalf("list Go packages: %v\n%s", err, failure.Stderr)
		}
		t.Fatal(err)
	}
	type packageInfo struct {
		ImportPath string
		Imports    []string
		Standard   bool
	}
	packages := map[string]packageInfo{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var pkg packageInfo
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		packages[pkg.ImportPath] = pkg
	}
	const root = "thrasymedes/internal/"
	layers := map[string]bool{"domain": false, "usecase": false, "presentation": false, "infrastructure": false}
	for path, pkg := range packages {
		if !strings.HasPrefix(path, root) {
			continue
		}
		layer, _, _ := strings.Cut(strings.TrimPrefix(path, root), "/")
		if _, checked := layers[layer]; !checked {
			continue
		}
		layers[layer] = true
		for _, dep := range pkg.Imports {
			if packages[dep].Standard {
				continue
			}
			inLayer := func(name string) bool { return dep == root+name || strings.HasPrefix(dep, root+name+"/") }
			allowed := inLayer(layer) || (layer != "domain" && inLayer("domain"))
			if layer == "infrastructure" {
				allowed = allowed || inLayer("usecase") || !strings.HasPrefix(dep, root)
			}
			if layer == "presentation" {
				allowed = allowed || inLayer("usecase") || dep == root+"app" || dep == "golang.org/x/sys/unix"
			}
			if !allowed {
				t.Errorf("%s must not import %s", path, dep)
			}
		}
	}
	for layer, checked := range layers {
		if !checked {
			t.Errorf("no packages in checked layer %q", layer)
		}
	}
}
