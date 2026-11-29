package provider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/unix"
	"thrasymedes/internal/domain/modelroute"
)

const preservedConfig = `schema: thras.config/v1
model: {default_route: existing, tuning: {future: true}}
providers: {fixture: {kind: openai-chat-completions, base_url: 'https://fixture.invalid/v1'}}
accounts: {fixture: {endpoint: fixture, credential: 'env:FIXTURE_KEY'}}
routes: {existing: {account: fixture, model: keep-this-alias}}
unknown: &settings {version: 9, flags: [a, b]}
copy: *settings
`

func configFixture(t *testing.T, body string) (workspace, path string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("OPENAI_API_KEY", "isolated-credential-canary")
	path = filepath.Join(home, ".config", "thras", "config.yaml")
	if body != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		putConfig(t, path, body)
	}
	return t.TempDir(), path
}

func putConfig(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func configContents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func apiChoice(model string) modelroute.APIDefault {
	return modelroute.APIDefault{Endpoint: "https://api.openai.com/v1", Account: "env:OPENAI_API_KEY", Model: model}
}

func TestAPIDefaultPreservesConfigurationAndAliases(t *testing.T) {
	workspace, path := configFixture(t, preservedConfig)
	oldInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	save, err := ReadAPIDefault(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if err := save(context.Background(), apiChoice("fixed-api-model")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 || os.SameFile(oldInfo, info) {
		t.Fatal("expected a private replacement inode", err)
	}
	result := configContents(t, path)
	if strings.Contains(result, "isolated-credential-canary") {
		t.Fatal("saved a credential")
	}
	var reread map[string]any
	if err := yaml.Unmarshal([]byte(result), &reread); err != nil {
		t.Fatal(err)
	}
	model := reread["model"].(map[string]any)
	if model["default_route"] != nil || model["tuning"].(map[string]any)["future"] != true || reread["copy"].(map[string]any)["version"] != 9 {
		t.Fatal("default save did not preserve independent model settings and alias")
	}
	config, err := LoadCustomConfig(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if config.Routes["existing"].Model != "keep-this-alias" || config.Accounts["fixture"].Credential != "env:FIXTURE_KEY" || config.Providers["fixture"].BaseURL != "https://fixture.invalid/v1" {
		t.Fatal("default save changed an existing route declaration")
	}
	selection, found, err := config.SelectionConfig().ResolveRoute("", false)
	if !found || err != nil || selection.APIModel != "fixed-api-model" {
		t.Fatal("saved API default did not reload", err)
	}
}

func TestAPIDefaultCompetingSaves(t *testing.T) {
	for _, initial := range []string{"missing", "existing"} {
		t.Run(initial, func(t *testing.T) {
			body := ""
			if initial == "existing" {
				body = preservedConfig
			}
			workspace, path := configFixture(t, body)
			start := make(chan struct{})
			results := make(chan error, 2)
			for _, model := range []string{"first-choice", "second-choice"} {
				save, err := ReadAPIDefault(workspace)
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					<-start
					results <- save(context.Background(), apiChoice(model))
				}()
			}
			close(start)
			a, b := <-results, <-results
			if !((a == nil && errors.Is(b, ErrConfigConflict)) || (b == nil && errors.Is(a, ErrConfigConflict))) {
				t.Fatalf("expected one durable winner and one conflict: %v / %v", a, b)
			}
			data := configContents(t, path)
			if strings.Contains(data, "first-choice") == strings.Contains(data, "second-choice") {
				t.Fatal("expected exactly one binding")
			}
		})
	}
}

func TestAPIDefaultRejectsInterveningChanges(t *testing.T) {
	for _, change := range []string{"in-place", "same bytes replacement", "ancestor replacement", "symlink ancestor", "hardlink", "missing file created"} {
		t.Run(change, func(t *testing.T) {
			body := preservedConfig
			if change == "missing file created" {
				body = ""
			}
			workspace, path := configFixture(t, body)
			save, err := ReadAPIDefault(workspace)
			if err != nil {
				t.Fatal(err)
			}
			want := preservedConfig
			var mutate error
			switch change {
			case "in-place":
				want += "intervening: true\n"
				putConfig(t, path, want)
			case "same bytes replacement":
				putConfig(t, path+".replacement", want)
				mutate = os.Rename(path+".replacement", path)
			case "ancestor replacement", "symlink ancestor":
				dir := filepath.Dir(path)
				if err := os.Rename(dir, dir+".old"); err != nil {
					t.Fatal(err)
				}
				if change == "symlink ancestor" {
					mutate = os.Symlink(dir+".old", dir)
				} else {
					if err := os.Mkdir(dir, 0700); err != nil {
						t.Fatal(err)
					}
					mutate = os.Rename(filepath.Join(dir+".old", "config.yaml"), path)
				}
			case "hardlink":
				mutate = os.Link(path, path+".link")
			case "missing file created":
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				putConfig(t, path, want)
			}
			if mutate != nil {
				t.Fatal(mutate)
			}
			if err := save(context.Background(), apiChoice("not-saved")); err == nil {
				t.Fatal("accepted intervening configuration change")
			}
			if configContents(t, path) != want {
				t.Fatal("overwrote competing configuration")
			}
		})
	}
}

func TestAPIDefaultPublicationFailures(t *testing.T) {
	for _, fault := range []string{"short write", "rename", "pre-commit sync", "post-commit sync", "missing rollback", "rollback sync failure", "external edit before rollback", "rollback rename failure", "existing file edited during staging", "missing file created at publish"} {
		t.Run(fault, func(t *testing.T) {
			body := preservedConfig
			if fault == "missing file created at publish" || fault == "missing rollback" {
				body = ""
			}
			workspace, path := configFixture(t, body)
			publication := productionConfigPublication()
			want := errSaveConfig
			switch fault {
			case "short write":
				publication.write = func(f *os.File, data []byte) (int, error) { return f.Write(data[:5]) }
			case "rename":
				publication.replace = func(int, string, bool) error { return unix.EACCES }
			case "pre-commit sync":
				publication.syncDir = func(int) error { return unix.EIO }
			case "post-commit sync", "missing rollback", "rollback sync failure", "rollback rename failure", "external edit before rollback":
				want = errSyncConfig
				if fault == "rollback sync failure" || fault == "rollback rename failure" || fault == "external edit before rollback" {
					want = errUnknownConfig
				}
				if fault == "rollback rename failure" {
					replace := publication.replace
					calls := 0
					publication.replace = func(fd int, staged string, missing bool) error {
						calls++
						if calls == 2 {
							return unix.EIO
						}
						return replace(fd, staged, missing)
					}
				}
				if fault == "missing rollback" {
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
				}
				calls := 0
				publication.syncDir = func(fd int) error {
					calls++
					if calls == 2 && fault == "external edit before rollback" {
						body += "external: true\n"
						putConfig(t, path, body)
					}
					if calls == 2 || (calls == 3 && fault == "rollback sync failure") {
						return unix.EIO
					}
					return unix.Fsync(fd)
				}
			case "existing file edited during staging":
				want = ErrConfigConflict
				body += "intervening: true\n"
				publication.write = func(f *os.File, data []byte) (int, error) {
					putConfig(t, path, body)
					return f.Write(data)
				}
				publication.replace = func(int, string, bool) error {
					t.Fatal("attempted publication after final version check should have detected an edit")
					return nil
				}
			case "missing file created at publish":
				want = ErrConfigConflict
				body = preservedConfig
				realReplace := publication.replace
				publication.replace = func(fd int, staged string, missing bool) error {
					putConfig(t, path, body)
					return realReplace(fd, staged, missing)
				}
			}
			save, err := publication.readAPIDefault(workspace)
			if err != nil {
				t.Fatal(err)
			}
			if err := save(context.Background(), apiChoice("staged-model")); !errors.Is(err, want) {
				t.Fatalf("expected %v, got %v", want, err)
			}
			if fault == "missing rollback" {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("publication survived rollback: %v", err)
				}
				entries, err := os.ReadDir(filepath.Dir(path))
				if err != nil || len(entries) != 0 {
					t.Fatalf("staged artifacts: %v, %v", entries, err)
				}
				return
			}
			if fault == "rollback rename failure" {
				cfg, err := LoadCustomConfig(workspace)
				if err != nil || cfg.Model.OpenAIDefault == nil || cfg.Model.OpenAIDefault.Model != "staged-model" {
					t.Fatalf("expected the visible but unconfirmed publication: %v", err)
				}
			} else if data := configContents(t, path); data != body {
				t.Fatal("failed publication modified the previous file")
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 || entries[0].Name() != "config.yaml" {
				t.Fatal("failed publication left staged artifacts", err)
			}
		})
	}
}

func TestAPIDefaultRefusesUnsafeConfig(t *testing.T) {
	for _, condition := range []string{"malformed", "oversize", "group writable", "symlink", "fifo", "ambiguous unknown mapping", "model shared via anchor", "inside workspace"} {
		t.Run(condition, func(t *testing.T) {
			body := preservedConfig
			switch condition {
			case "malformed":
				body += "[broken\n"
			case "oversize":
				body += "#" + strings.Repeat("x", 129<<10)
			case "ambiguous unknown mapping":
				body += "opaque: {retry: true, retry: false}\n"
			case "model shared via anchor":
				body = strings.Replace(body, "model: {", "model: &shared {", 1) + "also: *shared\n"
			}
			workspace, path := configFixture(t, body)
			var err error
			switch condition {
			case "group writable":
				err = os.Chmod(path, 0660)
			case "inside workspace":
				workspace = os.Getenv("HOME")
			case "fifo", "symlink":
				if err := os.Rename(path, path+".original"); err != nil {
					t.Fatal(err)
				}
				if condition == "fifo" {
					err = unix.Mkfifo(path, 0600)
				} else {
					err = os.Symlink(path+".original", path)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			save, err := ReadAPIDefault(workspace)
			if err == nil {
				err = save(context.Background(), apiChoice("not-saved"))
			}
			if err == nil {
				t.Fatal("accepted unsafe or unpreservable config")
			}
			if condition == "fifo" || condition == "symlink" {
				path += ".original"
			}
			if configContents(t, path) != body {
				t.Fatal("modified original config on refusal")
			}
		})
	}
}
