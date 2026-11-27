package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/presentation/cli"
)

type prFixture struct {
	refs  app.PullRequestRefs
	reads int
}

func (p *prFixture) Resolve(context.Context, app.PullRequest) (app.PullRequestRefs, error) {
	p.reads++
	return p.refs, nil
}

func TestM6PRPreparationAndLegacyApprovalNeverWriteRemotely(t *testing.T) {
	_, workspace := worktreeFixture(t)
	workspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Chdir(workspace)
	info, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	id := session.IdentifyFile(info)
	log, err := session.Create(session.Header{Workspace: workspace, Device: id.Device, Inode: id.Inode, GitBacked: true, Provider: "openai", Model: "fixture"}, info)
	if err != nil {
		t.Fatal(err)
	}
	refs := app.PullRequestRefs{RepositoryID: "repo-id", BaseCommit: strings.Repeat("a", 40), HeadCommit: strings.Repeat("b", 40)}
	request := app.PullRequest{Repository: "github.com/example/repo", Base: "main", Head: "topic", Title: "Exact title", Body: "First\nSecond"}
	want := app.PinnedPullRequest{PullRequest: request, PullRequestRefs: refs}
	t.Cleanup(func() { _ = log.Close() })
	fixture := &prFixture{refs: refs}
	run := func(exit int, args ...string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if got := cli.Run(context.Background(), append([]string{"pr"}, args...), &out, &stderr, nil, nil, fixture, cli.RunOptions{Session: applicationDependencies()}); got != exit {
			t.Fatalf("exit %d, want %d: %s %s", got, exit, &out, &stderr)
		}
		var draft app.PinnedPullRequest
		if err := json.Unmarshal(out.Bytes(), &draft); err != nil || draft != want || !strings.Contains(stderr.String(), "manually") {
			t.Fatalf("unexpected handoff: %s %s (%v)", &out, &stderr, err)
		}
	}
	run(0, "prepare", "--session", log.ID, "--repo", request.Repository, "--base", request.Base, "--head", request.Head, "--title", request.Title, "--body", request.Body)
	if _, gates, err := session.InspectGates(log.ID, info); err != nil || len(gates) != 0 {
		t.Fatalf("preparation changed the gate history: %+v (%v)", gates, err)
	}
	gate, err := log.RequestGate(log.NextTaskID(), app.PullRequestGate, want, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.DecideGate(gate.ID, gate.Kind, gate.Fingerprint, true); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	run(1, "create", gate.ID, gate.Fingerprint)
	var ignored, refusal bytes.Buffer
	if exit := cli.Run(context.Background(), []string{"gate", "approve", gate.ID, gate.Kind, gate.Fingerprint}, &ignored, &refusal, nil, nil, fixture, cli.RunOptions{Session: applicationDependencies()}); exit != 1 || !strings.Contains(refusal.String(), "PR creation is manual") {
		t.Fatalf("legacy approval was not retired: %d %s", exit, &refusal)
	}
	if fixture.reads != 1 {
		t.Fatalf("legacy create contacted GitHub: %d total reads", fixture.reads)
	}
}
