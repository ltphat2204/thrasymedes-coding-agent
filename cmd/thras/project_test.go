package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

type projectPackage struct {
	Path, Name string
	Scripts    []string
}

type projectReceipt struct {
	Manager    string
	Lockfiles  []string
	Packages   []projectPackage
	TypeScript []string `json:"typescript_configs"`
	Truncated  bool
}

func TestProjectCLIReadsNodeWorkspacesWithoutSideEffects(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  projectReceipt
	}{
		{
			name: "npm",
			files: map[string]string{
				"package.json":                       `{"name":"root","packageManager":"npm@10.0.0","workspaces":{"packages":["packages/*","packages/lib"]},"scripts":{"test":"echo ran > script-executed","lint":"exit 0"}}`,
				"package-lock.json":                  `{}`,
				"npm-shrinkwrap.json":                `{}`,
				"tsconfig.base.json":                 `{}`,
				"packages/lib/package.json":          `{"name":"@app/lib","scripts":{"build":"echo ran > script-executed"}}`,
				"packages/lib/tsconfig.json":         `{}`,
				"packages/config-only/tsconfig.json": `{}`,
				"unrelated/package.json":             `{"name":"unrelated"}`,
				"unrelated/tsconfig.json":            `{}`,
			},
			want: projectReceipt{
				Manager: "npm", Lockfiles: []string{"npm-shrinkwrap.json", "package-lock.json"},
				Packages:   []projectPackage{{".", "root", []string{"lint", "test"}}, {"packages/lib", "@app/lib", []string{"build"}}},
				TypeScript: []string{"packages/lib/tsconfig.json", "tsconfig.base.json"},
			},
		},
		{
			name: "pnpm",
			files: map[string]string{
				"package.json":                              `{"name":"root","workspaces":["legacy/*"],"scripts":{"test":"echo ran > script-executed"}}`,
				"pnpm-workspace.yaml":                       "packages:\n  - '{apps/**,modules/*}'\n  - '!{apps/archive,modules/private}/**'\n",
				"pnpm-lock.yaml":                            `lockfileVersion: '9.0'`,
				"apps/frontend/package.json":                `{"name":"frontend","scripts":{"test":"echo ran > script-executed"}}`,
				"apps/frontend/tsconfig.json":               `{}`,
				"apps/nested/backend/package.json":          `{"name":"backend"}`,
				"apps/archive/old/package.json":             `{"name":"archived"}`,
				"apps/node_modules/dependency/package.json": `{"name":"dependency"}`,
				"legacy/ignored/package.json":               `{"name":"legacy"}`,
				"modules/shared/package.json":               `{"name":"shared"}`,
				"modules/private/package.json":              `{"name":"private"}`,
				"modules/shared/tsconfig.build.json":        `{}`,
				"tsconfig.json":                             `{}`,
			},
			want: projectReceipt{
				Manager: "pnpm", Lockfiles: []string{"pnpm-lock.yaml"},
				Packages:   []projectPackage{{".", "root", []string{"test"}}, {"apps/frontend", "frontend", []string{"test"}}, {"apps/nested/backend", "backend", nil}, {"modules/shared", "shared", nil}},
				TypeScript: []string{"apps/frontend/tsconfig.json", "modules/shared/tsconfig.build.json", "tsconfig.json"},
			},
		},
		{name: "plain directory", files: map[string]string{"README.md": "not a project\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			for name, contents := range tc.files {
				c.file(name, contents)
			}
			before := projectTree(t, c.workspace)
			homeBefore := projectTree(t, c.home)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("project contacted the provider at %s", r.URL.Path)
				http.Error(w, "unexpected provider request", http.StatusBadRequest)
			}))
			defer srv.Close()
			bin := t.TempDir()
			for _, tool := range []string{"npm", "npx", "pnpm", "pnpx", "node", "corepack", "yarn", "bun", "typescript-language-server"} {
				if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\nprintf ran > \"$THRAS_TEST_LAUNCH\"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			launch := filepath.Join(bin, "launched")
			cmd := c.cmd(srv.URL, "project")
			cmd.Env = append(cmd.Env, "PATH="+bin, "THRAS_TEST_LAUNCH="+launch)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("thras project: %v\n%s", err, out)
			}
			var got projectReceipt
			if err := json.Unmarshal(out, &got); err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("thras project: %s\nwant %+v (JSON error: %v)", out, tc.want, err)
			}
			if _, err := os.Lstat(launch); !os.IsNotExist(err) {
				t.Fatalf("toolchain ran or launch marker could not be checked: %v", err)
			}
			if after := projectTree(t, c.workspace); !reflect.DeepEqual(before, after) {
				t.Fatalf("project changed the checkout: before %v, after %v", before, after)
			}
			if after := projectTree(t, c.home); !reflect.DeepEqual(homeBefore, after) {
				t.Fatalf("project wrote local state: before %v, after %v", homeBefore, after)
			}
		})
	}
}

func TestProjectCLIDoesNotOfferMemberScriptsAsChecks(t *testing.T) {
	c := newCLI(t)
	c.file("package.json", `{"workspaces":["packages/*"],"scripts":{"test":"exit 0"}}`)
	c.file("packages/lib/package.json", `{"name":"lib","scripts":{"build":"echo ran > script-executed"}}`)
	out := expectExit(t, c.cmd("", "project"), 0)
	var receipt projectReceipt
	if err := json.Unmarshal([]byte(out), &receipt); err != nil || len(receipt.Packages) != 2 || !slices.Equal(receipt.Packages[1].Scripts, []string{"build"}) {
		t.Fatalf("expected discovered member script: %s (%v)", out, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := offeredNPMNames(t, readRequest(t, r)); !slices.Equal(got, []string{"test"}) {
			t.Errorf("offered checks: %v; want only the root npm test", got)
		}
		answer(w, "Root check only.", nil)
	}))
	defer srv.Close()
	finishedSession(t, expectExit(t, c.cmd(srv.URL, "run", "--output", "jsonl", "List checks without running them"), 0), "Root check only.")
	assertNoCheckFile(t, c, "script-executed")
	assertNoCheckFile(t, c, "packages/lib/script-executed")
}

func projectTree(t *testing.T, root string) map[string]struct {
	mode os.FileMode
	data string
} {
	t.Helper()
	type entry = struct {
		mode os.FileMode
		data string
	}
	tree := make(map[string]entry)
	if err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var data []byte
		if info.Mode().IsRegular() {
			data, err = os.ReadFile(filepath.Join(root, path))
		}
		tree[path] = entry{info.Mode(), string(data)}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return tree
}
