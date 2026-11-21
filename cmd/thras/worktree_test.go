package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func worktreeGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func worktreeContents(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func worktreeAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be absent, stat error: %v", path, err)
	}
}

func worktreeRun(t *testing.T, cmd *exec.Cmd, wantExit int) ([]byte, string) {
	t.Helper()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	code := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != wantExit {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, wantExit, out, &stderr)
	}
	return out, stderr.String()
}

func worktreeFixture(t *testing.T) (cliFixture, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required for the managed-worktree fixture")
	}
	c := newCLI(t)
	worktreeGit(t, c.workspace, "init", "-q", "-b", "source")
	worktreeGit(t, c.workspace, "config", "user.name", "Worktree Fixture")
	worktreeGit(t, c.workspace, "config", "user.email", "fixture@example.invalid")
	return c, c.workspace
}

func TestManagedWorktreeStartsFromCommitAndResumesOnlyFromOriginalCheckout(t *testing.T) {
	c, source := worktreeFixture(t)
	c.file("tracked.txt", "committed contents\n")
	c.file("package.json", `{"name":"managed-committed"}`)
	c.file(".gitattributes", "tracked.txt filter=worktree-test\n")
	c.file(".gitignore", ".env\nnode_modules/\n")
	c.file("bin/task", "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(source, "bin/task"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tracked.txt", filepath.Join(source, "tracked-link")); err != nil {
		t.Fatal(err)
	}
	worktreeGit(t, source, "add", ".")
	worktreeGit(t, source, "commit", "-qm", "base")
	base := worktreeGit(t, source, "rev-parse", "HEAD")
	c.file(".gitmodules", "[submodule \"fixture\"]\n\tpath = vendor/sub\n\turl = ./unavailable-submodule\n")
	worktreeGit(t, source, "add", ".gitmodules")
	worktreeGit(t, source, "update-index", "--add", "--cacheinfo", "160000,"+base+",vendor/sub")
	worktreeGit(t, source, "commit", "-qm", "record gitlink")
	start := worktreeGit(t, source, "rev-parse", "HEAD")

	c.file("tracked.txt", "staged contents\n")
	c.file("staged-only.txt", "staged addition\n")
	worktreeGit(t, source, "add", "tracked.txt", "staged-only.txt")
	dirty := map[string]string{
		"tracked.txt": "unstaged contents\n", "staged-only.txt": "staged addition\n", "package.json": `{"name":"dirty-source"}`,
		"untracked.txt": "untracked\n", ".env": "local secret\n", "node_modules/local/index.js": "local dependency\n",
	}
	for name, content := range dirty {
		c.file(name, content)
	}
	indexPath := filepath.Join(source, ".git", "index")
	originalIndex := worktreeContents(t, indexPath)
	for _, hook := range []string{"post-checkout", "reference-transaction"} {
		name := ".git/hooks/" + hook
		c.file(name, "#!/bin/sh\nprintf ran > \"$0.ran\"\n")
		if err := os.Chmod(filepath.Join(source, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	filterMarker := filepath.Join(c.home, "filter.ran")
	filter := "touch '" + strings.ReplaceAll(filterMarker, "'", "'\\''") + "'; cat"
	worktreeGit(t, source, "config", "filter.worktree-test.smudge", filter)
	worktreeGit(t, source, "config", "filter.worktree-test.clean", filter)
	worktreeGit(t, source, "config", "filter.worktree-test.required", "true")
	worktreeGit(t, source, "config", "submodule.recurse", "true")

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch body, n := readRequest(t, r), requests.Add(1); n {
		case 1:
			complete(w, []obj{toolCall("committed", "read_file", `{"path":"tracked.txt"}`),
				toolCall("gitfile", "read_file", `{"path":".git"}`)}, nil)
		case 2:
			if !strings.Contains(body, "committed contents") || !strings.Contains(body, "Git metadata is excluded") || strings.Contains(body, "unstaged contents") {
				t.Errorf("broker did not expose only the managed checkout's tracked file: %s", body)
			}
			answer(w, "read committed file", nil)
		case 3:
			answer(w, "resumed original checkout", nil)
		default:
			t.Errorf("unexpected model request %d", n)
			answer(w, "unexpected", nil)
		}
	}))
	defer server.Close()
	out, stderr := worktreeRun(t, c.cmd(server.URL, "run", "--workspace", "worktree", "--output", "jsonl", "Read committed file"), 0)
	id := finishedSession(t, out, "read committed file")
	log, _ := c.session(id)
	header := log[0]["data"].(map[string]any)
	path, ok := header["workspace"].(string)
	if !ok || path == "" || header["workspace_mode"] != "worktree" || !strings.Contains(stderr, "Managed worktree: "+path) {
		t.Fatalf("managed path was not reported and saved: %v\n%s", header, stderr)
	}
	branch := worktreeGit(t, path, "symbolic-ref", "--short", "HEAD")
	if commit := worktreeGit(t, path, "rev-parse", "HEAD"); commit != start || branch == "source" {
		t.Fatalf("managed checkout started at %s on %s; want %s on a different branch", commit, branch, start)
	}
	if gitIndex := worktreeGit(t, path, "show", ":tracked.txt"); gitIndex != "committed contents" {
		t.Fatalf("managed index did not start at the commit: %q", gitIndex)
	}
	for _, name := range []string{"staged-only.txt", "untracked.txt", ".env", "node_modules", "vendor/sub/.git"} {
		worktreeAbsent(t, filepath.Join(path, name))
	}
	if mode, err := os.Stat(filepath.Join(path, "bin/task")); err != nil || mode.Mode().Perm()&0100 == 0 {
		t.Fatalf("executable bit not preserved: %v (%v)", mode, err)
	}
	if dest, err := os.Readlink(filepath.Join(path, "tracked-link")); err != nil || dest != "tracked.txt" {
		t.Fatalf("tracked symlink not preserved: %q (%v)", dest, err)
	}
	for _, name := range []string{filterMarker, filepath.Join(source, ".git/hooks/post-checkout.ran"), filepath.Join(source, ".git/hooks/reference-transaction.ran")} {
		worktreeAbsent(t, name)
	}
	if !bytes.Equal(originalIndex, worktreeContents(t, indexPath)) || worktreeGit(t, source, "symbolic-ref", "--short", "HEAD") != "source" || worktreeGit(t, source, "rev-parse", "HEAD") != start {
		t.Fatal("source index, branch or commit changed")
	}
	for name, content := range dirty {
		if got := string(worktreeContents(t, filepath.Join(source, name))); got != content {
			t.Fatalf("source file %s changed: %q", name, got)
		}
	}

	managed := c
	managed.workspace = path
	worktreeRun(t, c.cmd("", "resume", id), 1)
	worktreeRun(t, managed.cmd("", "run", "Fresh unmanaged invocation"), 1)
	worktreeRun(t, managed.cmd("", "resume", "--workspace", "direct", id), 2)
	resume := managed.cmd(server.URL, "resume", "--output", "jsonl", id)
	resume.Stdin = strings.NewReader("Check resumed checkout\n")
	out, _ = worktreeRun(t, resume, 0)
	if got := finishedSession(t, out, "resumed original checkout"); got != id || requests.Load() != 3 {
		t.Fatalf("resume used the wrong session: %s (model requests: %d)", got, requests.Load())
	}

	out, _ = worktreeRun(t, managed.cmd("", "project", "--session", id), 0)
	if !bytes.Contains(out, []byte("managed-committed")) {
		t.Fatalf("session-scoped project did not inspect managed checkout: %s", out)
	}
	worktreeRun(t, c.cmd("", "project", "--session", id), 1)
	worktreeRun(t, managed.cmd("", "project"), 1)

	managed.file("managed-only.txt", "live managed status\n")
	out, _ = worktreeRun(t, managed.cmd("", "git", "status", "--session", id), 0)
	if !bytes.Contains(out, []byte("?? managed-only.txt")) || bytes.Contains(out, []byte("untracked.txt")) {
		t.Fatalf("session-scoped Git status did not inspect only the managed checkout: %s", out)
	}
	worktreeRun(t, c.cmd("", "git", "status", "--session", id), 1)
	worktreeRun(t, managed.cmd("", "git", "status"), 1)
	worktreeAbsent(t, filterMarker)

	gitfile := worktreeContents(t, filepath.Join(path, ".git"))
	managed.file(".git", "gitdir: /unverified\n")
	worktreeRun(t, managed.cmd("", "resume", id), 1)
	managed.file(".git", string(gitfile))
	moved := managed
	moved.workspace = path + "-moved"
	if err := os.Rename(path, moved.workspace); err != nil {
		t.Fatal(err)
	}
	worktreeRun(t, moved.cmd("", "resume", id), 1)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	managed.file(".git", string(gitfile))
	worktreeRun(t, managed.cmd("", "resume", id), 1)
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved.workspace, path); err != nil {
		t.Fatal(err)
	}
	worktreeGit(t, source, "worktree", "remove", "--force", path)
	worktreeRun(t, c.cmd("", "resume", id), 1)
	worktreeAbsent(t, path)
	worktreeGit(t, source, "worktree", "add", "--no-checkout", path, branch)
	worktreeRun(t, managed.cmd("", "resume", id), 1)
}

func TestManagedWorktreeChatAndUnsupportedSources(t *testing.T) {
	c, source := worktreeFixture(t)
	worktreeRun(t, c.cmd("", "chat", "--workspace", "worktree"), 1) // unborn HEAD
	c.file("seed", "committed\n")
	worktreeGit(t, source, "add", "seed")
	worktreeGit(t, source, "commit", "-qm", "seed")
	out, stderr := worktreeRun(t, c.cmd("", "chat", "--workspace", "worktree", "--output", "jsonl"), 0)
	id := idleSession(t, "jsonl", out)
	log, _ := c.session(id)
	path := log[0]["data"].(map[string]any)["workspace"].(string)
	if !strings.Contains(stderr, "Managed worktree: "+path) || string(worktreeContents(t, filepath.Join(path, "seed"))) != "committed\n" {
		t.Fatalf("chat did not preserve or report the managed worktree: %s", stderr)
	}

	linked := c
	linked.workspace = filepath.Join(t.TempDir(), "unmanaged")
	worktreeGit(t, source, "worktree", "add", "--detach", linked.workspace)
	worktreeRun(t, linked.cmd("", "chat"), 1)
	worktreeRun(t, linked.cmd("", "chat", "--workspace", "worktree"), 1)

	plain := newCLI(t)
	out, stderr = worktreeRun(t, plain.cmd("", "chat", "--output", "jsonl"), 0)
	id = idleSession(t, "jsonl", out)
	log, _ = plain.session(id)
	if log[0]["data"].(map[string]any)["workspace_mode"] != "direct" || strings.Contains(stderr, "Managed worktree:") {
		t.Fatalf("plain directory did not default to direct: %s", stderr)
	}
	worktreeRun(t, plain.cmd("", "chat", "--workspace", "worktree"), 1)
}
