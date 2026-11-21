package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/session"
)

type prFixture struct {
	refs                  app.PullRequestRefs
	resolveErr, createErr error
	reads                 int
	created               []app.PinnedPullRequest
}

func (f *prFixture) Resolve(context.Context, app.PullRequest) (app.PullRequestRefs, error) {
	f.reads++
	return f.refs, f.resolveErr
}

func (f *prFixture) Create(_ context.Context, pr app.PinnedPullRequest) (int, error) {
	f.created = append(f.created, pr)
	return 42, f.createErr
}

func TestM6SeparateGitHubPRApproval(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if out, err := exec.Command("git", "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	cwd, err := os.Getwd()
	if err == nil {
		cwd, err = filepath.EvalSymlinks(cwd)
	}
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cwd)
	if err != nil {
		t.Fatal(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	log, err := session.Create(session.Header{Workspace: cwd, Device: uint64(st.Dev), Inode: uint64(st.Ino), GitBacked: true, Provider: "openai", Model: "fixture"}, info)
	if err != nil {
		t.Fatal(err)
	}
	id := log.ID
	log.Close()

	original := app.PullRequestRefs{RepositoryID: "repo-id", BaseCommit: strings.Repeat("a", 40), HeadCommit: strings.Repeat("b", 40)}
	fixture := &prFixture{refs: original}
	runCommand := func(want int, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		var code int
		if args[0] == "gate" {
			code = gateCommand(args[1:], &out, &stderr)
		} else {
			code = pullRequestCommand(context.Background(), args, &out, &stderr, fixture)
		}
		if code != want {
			t.Fatalf("%v exit %d, want %d: stdout=%s stderr=%s", args, code, want, &out, &stderr)
		}
		if code == 1 {
			return stderr.String()
		}
		return out.String()
	}
	readGate := func(out string) session.Gate {
		t.Helper()
		var g session.Gate
		if err := json.Unmarshal([]byte(out), &g); err != nil || g.ID == "" {
			t.Fatalf("invalid gate: %v: %s", err, out)
		}
		return g
	}
	target := app.PullRequest{Repository: "github.com/example/project", Base: "main", Head: "topic/ready", Title: "Fix title", Body: "line 1\nline 2"}
	propose := func() session.Gate {
		return readGate(runCommand(3, "propose", "--session", id, "--repo", target.Repository, "--base", target.Base,
			"--head", target.Head, "--title", target.Title, "--body", target.Body))
	}
	approve := func(g session.Gate) {
		runCommand(0, "gate", "approve", g.ID, app.PullRequestGate, g.Fingerprint)
	}
	g := propose()
	shown := readGate(runCommand(0, "gate", "show", g.ID))
	var pinned app.PinnedPullRequest
	if err := json.Unmarshal(shown.Action, &pinned); err != nil || pinned.PullRequest != target || pinned.PullRequestRefs != original || shown.Fingerprint != g.Fingerprint {
		t.Fatalf("proposal does not display exact target: %+v (%v)", shown, err)
	}
	for _, kind := range []string{"git-push", "git-commit"} {
		runCommand(1, "gate", "approve", g.ID, kind, g.Fingerprint)
	}
	runCommand(1, "gate", "approve", g.ID, app.PullRequestGate, strings.Repeat("f", 64))
	runCommand(3, "create", g.ID, g.Fingerprint)
	approve(g)
	runCommand(1, "create", g.ID, strings.Repeat("f", 64))
	if fixture.reads != 1 || len(fixture.created) != 0 {
		t.Fatal("inspection, approval or an unmatched execution contacted the adapter")
	}
	finished := readGate(runCommand(0, "create", g.ID, g.Fingerprint))
	if finished.Status != session.GateFinished || !strings.Contains(string(finished.Outcome), "https://github.com/example/project/pull/42") ||
		fixture.reads != 2 || len(fixture.created) != 1 || fixture.created[0] != pinned {
		t.Fatalf("wrong PR effect: %+v; calls: %+v", finished, fixture)
	}
	runCommand(1, "create", g.ID, g.Fingerprint)

	for _, changed := range []app.PullRequestRefs{
		{RepositoryID: "other", BaseCommit: original.BaseCommit, HeadCommit: original.HeadCommit},
		{RepositoryID: original.RepositoryID, BaseCommit: original.HeadCommit, HeadCommit: original.HeadCommit},
		{RepositoryID: original.RepositoryID, BaseCommit: original.BaseCommit, HeadCommit: original.BaseCommit},
	} {
		g = propose()
		approve(g)
		fixture.refs = changed
		if msg := runCommand(1, "create", g.ID, g.Fingerprint); !strings.Contains(msg, "drifted") {
			t.Fatal(msg)
		}
		fixture.refs = original
		runCommand(1, "create", g.ID, g.Fingerprint)
	}
	g = propose()
	approve(g)
	fixture.resolveErr = errors.New("branch unavailable")
	if msg := runCommand(1, "create", g.ID, g.Fingerprint); !strings.Contains(msg, "could not revalidate") {
		t.Fatal(msg)
	}
	fixture.resolveErr = nil
	g = propose()
	runCommand(0, "gate", "reject", g.ID, app.PullRequestGate, g.Fingerprint)
	runCommand(1, "create", g.ID, g.Fingerprint)
	if len(fixture.created) != 1 {
		t.Fatal("a refused gate attempted PR creation")
	}

	g = propose()
	approve(g)
	fixture.createErr = errors.New("connection lost after mutation")
	for range 2 {
		if msg := runCommand(1, "create", g.ID, g.Fingerprint); !strings.Contains(msg, "UNKNOWN") {
			t.Fatal(msg)
		}
	}
	if shown := readGate(runCommand(0, "gate", "show", g.ID)); shown.Status != session.GateUnknown || len(fixture.created) != 2 {
		t.Fatalf("unknown attempt was not preserved without retry: %+v; calls: %+v", shown, fixture)
	}
}
