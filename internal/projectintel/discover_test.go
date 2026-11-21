package projectintel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverReadsWorkspaceMetadataWithoutRunningScripts(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"root","packageManager":"pnpm@9.0.0","workspaces":["packages/*"],"scripts":{"test":"touch SHOULD_NOT_RUN"}}`)
	write("packages/lib/package.json", `{"name":"@demo/lib","scripts":{"build":"tsc"}}`)
	write("packages/app/tsconfig.json", `{}`)
	write("pnpm-lock.yaml", "lockfileVersion: '9.0'")
	got, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Manager != "pnpm" {
		t.Fatalf("manager = %q", got.Manager)
	}
	if !reflect.DeepEqual(got.Lockfiles, []string{"pnpm-lock.yaml"}) {
		t.Fatalf("lockfiles = %#v", got.Lockfiles)
	}
	if len(got.Packages) != 2 || got.Packages[1].Path != "packages/lib" || !reflect.DeepEqual(got.Packages[1].Scripts, []string{"build"}) {
		t.Fatalf("packages = %#v", got.Packages)
	}
	if !reflect.DeepEqual(got.TypeScript, []string{"packages/app/tsconfig.json"}) {
		t.Fatalf("tsconfig = %#v", got.TypeScript)
	}
	if _, err := os.Stat(filepath.Join(root, "SHOULD_NOT_RUN")); !os.IsNotExist(err) {
		t.Fatalf("script ran or artifact exists: %v", err)
	}
}
