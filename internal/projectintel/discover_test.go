package projectintel

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func writeMetadataFixture(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverExcludesLinkedAndNonRegularMetadata(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeMetadataFixture(t, outside, "package.json", `{"name":"outside"}`)
	writeMetadataFixture(t, outside, "tsconfig.json", `{}`)
	writeMetadataFixture(t, root, "package.json", `{"name":"root","workspaces":["../*","/elsewhere/*","packages/**",".git/**","node_modules/**"]}`)
	writeMetadataFixture(t, root, "packages/real/package.json", `{"name":"real"}`)
	writeMetadataFixture(t, root, "packages/hard/unused", "")
	writeMetadataFixture(t, root, "packages/fifo/unused", "")
	writeMetadataFixture(t, root, "packages/link-file/unused", "")
	writeMetadataFixture(t, root, ".git/package.json", `{"name":"git"}`)
	writeMetadataFixture(t, root, "node_modules/dependency/package.json", `{"name":"dependency"}`)
	writeMetadataFixture(t, root, "packages/real/tsconfig.ok.json", `{}`)
	for name, target := range map[string]string{
		"packages/link-dir":               outside,
		"packages/link-file/package.json": filepath.Join(outside, "package.json"),
		"packages/real/tsconfig.json":     filepath.Join(outside, "tsconfig.json"),
		"package-lock.json":               filepath.Join(outside, "package.json"),
		"pnpm-workspace.yaml":             filepath.Join(outside, "package.json"),
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(outside, "package.json"), filepath.Join(root, "packages/hard/package.json")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "packages/fifo/package.json"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Discover(root)
	want := Project{Manager: "npm", Packages: []Package{{Path: ".", Name: "root"}, {Path: "packages/real", Name: "real"}}, TypeScript: []string{"packages/real/tsconfig.ok.json"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("discovery = %+v, %v; want %+v", got, err, want)
	}
}

func TestDiscoverReportsLockfilesWithoutYarnOrBunTraversal(t *testing.T) {
	for _, manager := range []string{"yarn", "bun"} {
		t.Run(manager, func(t *testing.T) {
			root := t.TempDir()
			writeMetadataFixture(t, root, "package.json", fmt.Sprintf(`{"packageManager":%q,"workspaces":["packages/*"]}`, manager+"@1.2.3"))
			writeMetadataFixture(t, root, "packages/pkg/package.json", `{"name":"pkg"}`)
			locks := []string{"bun.lock", "bun.lockb", "npm-shrinkwrap.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock"}
			for _, lock := range locks {
				writeMetadataFixture(t, root, lock, "")
			}
			got, err := Discover(root)
			if err != nil || got.Manager != manager || !reflect.DeepEqual(got.Lockfiles, locks) || len(got.Packages) != 1 || got.Packages[0].Path != "." {
				t.Fatalf("discovery = %+v, %v", got, err)
			}
		})
	}
}

func TestDiscoverBoundsWork(t *testing.T) {
	t.Run("oversized metadata", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "package.json", `{"name":"root","workspaces":["packages/*"]}`)
		writeMetadataFixture(t, root, "packages/oversized/package.json", strings.Repeat(" ", manifestLimit)+`{"name":"large"}`)
		writeMetadataFixture(t, root, "packages/small/package.json", `{"name":"small"}`)
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != 2 || got.Packages[1].Name != "small" {
			t.Fatalf("discovery = %+v, %v", got, err)
		}
	})
	t.Run("package and config counts", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "package.json", `{"workspaces":["*","pkg-*"],"scripts":{"bad":false,"visible":"exit 0"}}`)
		for i := resultLimit + 1; i >= 0; i-- {
			writeMetadataFixture(t, root, fmt.Sprintf("pkg-%03d/package.json", i), `{}`)
			writeMetadataFixture(t, root, fmt.Sprintf("tsconfig.%03d.json", i), `{}`)
		}
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != resultLimit || len(got.TypeScript) != resultLimit ||
			got.Packages[resultLimit-1].Path != "pkg-254" || got.TypeScript[resultLimit-1] != "tsconfig.255.json" ||
			!reflect.DeepEqual(got.Packages[0].Scripts, []string{"visible"}) {
			t.Fatalf("discovery did not respect result limits: %d packages, %d configs, truncated=%v, err=%v", len(got.Packages), len(got.TypeScript), got.Truncated, err)
		}
	})
	t.Run("pattern budget retains no partial declaration", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "package.json", `{"workspaces":[`+strings.Repeat(`"packages/*",`, patternLimit)+`"!packages/ignored"]}`)
		writeMetadataFixture(t, root, "packages/ignored/package.json", `{"name":"ignored"}`)
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != 1 {
			t.Fatalf("discovery = %+v, %v", got, err)
		}
	})
	t.Run("brace alternatives share the pattern budget", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "package.json", `{"workspaces":["packages/*","!`+strings.Repeat("{a,b}", 10)+`"]}`)
		writeMetadataFixture(t, root, "packages/lib/package.json", `{"name":"lib"}`)
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != 1 {
			t.Fatalf("discovery = %+v, %v", got, err)
		}
	})
	t.Run("depth limit", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "pnpm-workspace.yaml", "packages: ['**']\n")
		writeMetadataFixture(t, root, strings.Repeat("level/", depthLimit)+"package.json", `{"name":"within-limit"}`)
		writeMetadataFixture(t, root, strings.Repeat("level/", depthLimit+1)+"package.json", `{"name":"too-deep"}`)
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != 1 || got.Packages[0].Name != "within-limit" {
			t.Fatalf("discovery = %+v, %v", got, err)
		}
	})
	t.Run("oversized directory", func(t *testing.T) {
		root := t.TempDir()
		writeMetadataFixture(t, root, "package.json", `{"workspaces":["packages/*"]}`)
		writeMetadataFixture(t, root, "tsconfig.json", `{}`)
		writeMetadataFixture(t, root, "packages/lib/package.json", `{"name":"lib"}`)
		for i := 0; i < entryLimit; i++ {
			writeMetadataFixture(t, root, fmt.Sprintf("packages/file-%04d", i), "")
		}
		got, err := Discover(root)
		if err != nil || !got.Truncated || len(got.Packages) != 1 || !reflect.DeepEqual(got.TypeScript, []string{"tsconfig.json"}) {
			t.Fatalf("discovery = %+v, %v", got, err)
		}
	})
}
