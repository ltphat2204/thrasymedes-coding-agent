package sessionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
)

const fixtureGitHub = "https://github.com/thras-fixture/reviewed.git"
const PushGate = core.PushGate

type PushRequest = core.PushRequest

type pushFixture struct {
	url           string
	writes        atomic.Int32
	beforePublish func()
	loseResult    bool
}

func (f *pushFixture) command(ctx context.Context, g pushGit, target string, args ...string) (*exec.Cmd, error) {
	if target != fixtureGitHub {
		return nil, errors.New("fixture target mismatch")
	}
	for i, arg := range args {
		if arg == target {
			args[i] = f.url
		}
	}
	cmd := g.command(ctx, args...)
	// Only this test seam can replace the checked GitHub URL and protocol.
	for i, v := range cmd.Env {
		if strings.HasPrefix(v, "GIT_ALLOW_PROTOCOL=") {
			cmd.Env[i] = "GIT_ALLOW_PROTOCOL=http"
		}
	}
	return cmd, nil
}
func (f *pushFixture) observe(ctx context.Context, g pushGit, target, branch string) (string, error) {
	return observePush(ctx, g, f.command, target, branch)
}
func (f *pushFixture) publish(ctx context.Context, g pushGit, a pushAction) error {
	if f.beforePublish != nil {
		f.beforePublish()
	}
	if err := publishPush(ctx, g, f.command, a); err != nil {
		return err
	}
	if f.loseResult {
		return errors.New("fixture lost transport result after receiving push")
	}
	return nil
}

type pushScenario struct {
	t                                                 *testing.T
	workspace, bare, owner, first, second, base, head string
	remote                                            *pushFixture
}

func fixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("/usr/bin/git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_AUTHOR_NAME=Fixture", "GIT_COMMITTER_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.com", "GIT_COMMITTER_EMAIL=fixture@example.com"}
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture git %v: %v: %s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func newPushScenario(t *testing.T) *pushScenario {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", filepath.Join(parent, "state"))
	work := filepath.Join(parent, "work")
	bare := filepath.Join(parent, "remote.git")
	fixtureGit(t, parent, "init", "-q", "-b", "work", work)
	fixtureGit(t, work, "commit", "-qm", "published base", "--allow-empty")
	base := fixtureGit(t, work, "rev-parse", "HEAD")
	fixtureGit(t, parent, "clone", "-q", "--bare", work, bare)
	fixtureGit(t, bare, "config", "http.receivepack", "true")
	fixtureGit(t, work, "remote", "add", "origin", fixtureGitHub)
	r := &pushFixture{}
	back := &cgi.Handler{Path: "/usr/bin/git", Dir: parent, Args: []string{"http-backend"}, Env: []string{"PATH=/usr/bin:/bin", "GIT_PROJECT_ROOT=" + parent, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}, Stderr: io.Discard}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == "/remote.git/git-receive-pack" {
			r.writes.Add(1)
		}
		back.ServeHTTP(w, req)
	}))
	t.Cleanup(server.Close)
	r.url = server.URL + "/remote.git"
	s := &pushScenario{t: t, workspace: work, bare: bare, base: base, remote: r}
	s.owner = s.journal("")
	fixtureGit(t, work, "commit", "-qm", "first reviewed commit", "--allow-empty")
	s.first = s.journal(fixtureGit(t, work, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(work, "tracked"), []byte("reviewed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, work, "add", "tracked")
	fixtureGit(t, work, "commit", "-qm", "second reviewed commit")
	s.head = fixtureGit(t, work, "rev-parse", "HEAD")
	s.second = s.journal(s.head)
	return s
}

func (s *pushScenario) journal(commit string) string {
	s.t.Helper()
	st, err := os.Stat(s.workspace)
	if err != nil {
		s.t.Fatal(err)
	}
	device, inode, err := IdentityNumbers(st)
	if err != nil {
		s.t.Fatal(err)
	}
	log, err := session.Create(session.Header{Workspace: s.workspace, Device: device, Inode: inode, GitBacked: true, Provider: "fixture", Model: "fixture"}, st)
	if err != nil {
		s.t.Fatal(err)
	}
	defer log.Close()
	id, _, _ := strings.Cut(log.NextTaskID(), ":")
	if commit != "" {
		g, err := log.RequestGate(log.NextTaskID(), "commit", map[string]string{"fixture": "review"}, time.Now().Add(time.Hour))
		if err != nil {
			s.t.Fatal(err)
		}
		if err := log.DecideGate(g.ID, "commit", g.Fingerprint, true); err != nil {
			s.t.Fatal(err)
		}
		finish, err := log.StartGate(g.ID, "commit", g.Fingerprint)
		if err != nil {
			s.t.Fatal(err)
		}
		if err := finish(map[string]string{"commit": commit}); err != nil {
			s.t.Fatal(err)
		}
	}
	return id
}

func (s *pushScenario) call(req PushRequest) (session.Gate, error) {
	req.Workspace = s.workspace
	deps := Dependencies()
	inspect := deps.Git.InspectGates
	deps.Git.InspectGates = func(id string, identity core.WorkspaceIdentity) (values.Header, []core.Gate, error) {
		if id == s.owner {
			s.t.Fatal("push reopened the already-held owner journal")
		}
		return inspect(id, identity)
	}
	deps.Git.Push = func(ctx context.Context, workspace string, header values.Header) (core.PushRepository, error) {
		return openPushRepository(ctx, workspace, header, s.remote)
	}
	return core.PushProposal(context.Background(), req, deps)
}
func (s *pushScenario) propose(branch string, commits ...string) (session.Gate, error) {
	return s.call(PushRequest{Operation: "propose", SessionID: s.owner, Branch: branch, CommitSessions: commits})
}
func (s *pushScenario) proposal() session.Gate {
	s.t.Helper()
	g, err := s.propose("work", s.first, s.second)
	if err != nil || g.Status != session.GatePending {
		s.t.Fatalf("propose: %+v %v", g, err)
	}
	return g
}
func (s *pushScenario) approve(g session.Gate) {
	s.t.Helper()
	if _, err := core.WorkspaceGate(s.workspace, g.ID, PushGate, g.Fingerprint, "approve", Dependencies()); err != nil {
		s.t.Fatal(err)
	}
}
func (s *pushScenario) execute(g session.Gate) (session.Gate, error) {
	return s.call(PushRequest{Operation: "execute", GateID: g.ID, Fingerprint: g.Fingerprint})
}
func (s *pushScenario) assertNoWrite() {
	s.t.Helper()
	if s.remote.writes.Load() != 0 {
		s.t.Fatal("unexpected remote write")
	}
}

func TestPushPublishesTwoReviewedCommitsOnlyAfterExactApproval(t *testing.T) {
	s := newPushScenario(t)
	// The source checkout and caller environment are not used by Git transport.
	marker := filepath.Join(s.workspace, "hook-ran")
	hook := "#!/bin/sh\ntouch '" + marker + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(s.workspace, ".git", "hooks", "pre-push"), []byte(hook), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "credential.helper")
	t.Setenv("GIT_CONFIG_VALUE_0", "!exit 1")
	fixtureGit(t, s.workspace, "pack-refs", "--all")
	fixtureGit(t, s.workspace, "gc", "--quiet")
	g := s.proposal()
	var action pushAction
	if err := json.Unmarshal(g.Action, &action); err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(fixtureGit(t, s.workspace, "rev-list", "--reverse", s.base+".."+s.head))
	if action.Target != fixtureGitHub || action.Branch != "work" || action.SourceBranch != "refs/heads/work" || action.Base != s.base || action.Head != s.head || len(action.Outgoing) != 2 || action.Outgoing[0].Commit != want[0] || action.Outgoing[1].Commit != want[1] {
		t.Fatalf("wrong proposal: %+v", action)
	}
	if status, err := s.call(PushRequest{Operation: "status", GateID: g.ID}); err != nil || status.Status != session.GatePending {
		t.Fatalf("status: %+v %v", status, err)
	}
	if _, err := s.execute(g); err == nil {
		t.Fatal("commit receipts authorized push")
	}
	if _, err := core.WorkspaceGate(s.workspace, g.ID, "commit", g.Fingerprint, "approve", Dependencies()); err == nil {
		t.Fatal("cross-action approval succeeded")
	}
	if _, err := core.WorkspaceGate(s.workspace, g.ID, PushGate, "wrong", "approve", Dependencies()); err == nil {
		t.Fatal("wrong fingerprint approved")
	}
	s.assertNoWrite()
	s.approve(g)
	wrong := g
	wrong.Fingerprint = "wrong"
	if _, err := s.execute(wrong); err == nil {
		t.Fatal("wrong execution fingerprint accepted")
	}
	s.assertNoWrite()
	if done, err := s.execute(g); err != nil || done.Status != session.GateFinished {
		t.Fatalf("execute: %+v %v", done, err)
	}
	if count := s.remote.writes.Load(); count != 1 {
		t.Fatalf("receive-pack POST count: %d", count)
	}
	if got := fixtureGit(t, s.bare, "rev-parse", "refs/heads/work"); got != s.head {
		t.Fatalf("remote branch = %s", got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("checkout hook ran")
	}
	if _, err := s.execute(g); err == nil || s.remote.writes.Load() != 1 {
		t.Fatal("completed gate replayed")
	}
}

func TestPushRefusesUnreviewedHistoryAndInvalidTargets(t *testing.T) {
	s := newPushScenario(t)
	if _, err := s.propose("work", s.second); err == nil || !strings.Contains(err.Error(), "unreviewed outgoing commit") {
		t.Fatalf("unreviewed history: %v", err)
	}
	if _, err := s.propose("new-branch", s.first, s.second); err == nil || !strings.Contains(err.Error(), s.base) {
		t.Fatalf("new branch did not include base history: %v", err)
	}
	for _, branch := range []string{"", "HEAD", "--force", "a:b", "refs/*", "@{-1}", "foo.lock", "foo bar"} {
		if _, err := s.propose(branch, s.first, s.second); err == nil {
			t.Fatalf("accepted branch %q", branch)
		}
	}
	for _, target := range []string{"file:///tmp/remote.git", "git@github.com:org/repo.git", "ext::touch x", "https://github.com:443/org/repo.git", "https://github.com.evil.test/org/repo.git", "https://github.com@evil.test/org/repo.git", "https://user@github.com/org/repo.git", "https://github.com/org/r%65po.git", "https://github.com/org/repo.git?foo=bar", "https://github.com/org/..git"} {
		fixtureGit(t, s.workspace, "remote", "set-url", "origin", target)
		if _, err := s.propose("work", s.first, s.second); err == nil || !strings.Contains(err.Error(), "origin must be") {
			t.Fatalf("target %s: %v", target, err)
		}
	}
	fixtureGit(t, s.workspace, "remote", "set-url", "origin", fixtureGitHub)
	for _, key := range []string{"remote.origin.pushurl", "remote.origin.receivepack", "remote.origin.vcs", "url.file:///tmp/.pushInsteadOf", "credential.helper", "include.path"} {
		fixtureGit(t, s.workspace, "config", key, "fixture")
		if _, err := s.propose("work", s.first, s.second); err == nil || !strings.Contains(err.Error(), "unsupported Git") {
			t.Fatalf("unsafe config %s: %v", key, err)
		}
		fixtureGit(t, s.workspace, "config", "--unset", key)
	}
	s.assertNoWrite()
}

func TestPushExaminesAllMergeParents(t *testing.T) {
	s := newPushScenario(t)
	fixtureGit(t, s.workspace, "switch", "-c", "side", s.base)
	fixtureGit(t, s.workspace, "commit", "-qm", "unreviewed side history", "--allow-empty")
	side := fixtureGit(t, s.workspace, "rev-parse", "HEAD")
	fixtureGit(t, s.workspace, "switch", "work")
	fixtureGit(t, s.workspace, "merge", "--no-ff", "-m", "reviewed merge", "side")
	merge := s.journal(fixtureGit(t, s.workspace, "rev-parse", "HEAD"))
	if _, err := s.propose("work", s.first, s.second, merge); err == nil || !strings.Contains(err.Error(), "unreviewed outgoing commit "+side) {
		t.Fatalf("unreviewed merge parent was not identified: %v", err)
	}
	s.assertNoWrite()
}

func TestPushRefusesDriftAndNonFastForward(t *testing.T) {
	for _, change := range []string{"url", "local branch", "local head", "remote branch", "remote ref race", "divergent history"} {
		t.Run(change, func(t *testing.T) {
			s := newPushScenario(t)
			if change == "divergent history" {
				fixtureGit(t, s.bare, "symbolic-ref", "HEAD", "refs/heads/work")
				tree := fixtureGit(t, s.bare, "rev-parse", s.base+"^{tree}")
				divergent := fixtureGit(t, s.bare, "commit-tree", tree, "-p", s.base, "-m", "someone else's remote commit")
				fixtureGit(t, s.bare, "update-ref", "refs/heads/work", divergent)
				if _, err := s.propose("work", s.first, s.second); err == nil || !strings.Contains(err.Error(), "not be a fast-forward") {
					t.Fatalf("divergent history accepted: %v", err)
				}
				s.assertNoWrite()
				return
			}
			g := s.proposal()
			s.approve(g)
			switch change {
			case "url":
				fixtureGit(t, s.workspace, "remote", "set-url", "origin", "https://github.com/thras-fixture/other.git")
			case "local branch":
				fixtureGit(t, s.workspace, "branch", "-m", "other")
			case "local head":
				fixtureGit(t, s.workspace, "commit", "-qm", "unreviewed drift", "--allow-empty")
			case "remote branch":
				fixtureGit(t, s.bare, "update-ref", "-d", "refs/heads/work")
			case "remote ref race":
				s.remote.beforePublish = func() { fixtureGit(t, s.bare, "update-ref", "-d", "refs/heads/work") }
			}
			observed, err := s.execute(g)
			want := session.GateStale
			if change == "remote ref race" {
				want = session.GateUnknown
			}
			if err == nil || observed.Status != want {
				t.Fatalf("drift accepted: %+v %v", observed, err)
			}
			s.assertNoWrite()
		})
	}
}

func TestPushOwnerCommitReceiptUsesHeldJournal(t *testing.T) {
	s := newPushScenario(t)
	// The owner supplies one of the reviewed commits. Reopening its journal
	// would fail its already-held append lock; use the ordinary public API.
	s.owner = s.second
	g := s.proposal()
	s.assertNoWrite()
	s.approve(g)
	if done, err := s.execute(g); err != nil || done.Status != session.GateFinished {
		t.Fatalf("same-owner publication: %s %v", done.Status, err)
	}
	if got := fixtureGit(t, s.bare, "rev-parse", "refs/heads/work"); got != s.head {
		t.Fatalf("remote head=%s", got)
	}
}

func TestPushUnknownNeverRetriesAcrossJournalReopen(t *testing.T) {
	s := newPushScenario(t)
	g := s.proposal()
	s.approve(g)
	s.remote.loseResult = true
	got, err := s.execute(g)
	if err == nil || got.Status != session.GateUnknown {
		t.Fatalf("lost result: %+v %v", got, err)
	}
	if got := fixtureGit(t, s.bare, "rev-parse", "refs/heads/work"); got != s.head {
		t.Fatalf("fixture should have published despite unknown: %s", got)
	}
	if status, err := s.call(PushRequest{Operation: "status", GateID: g.ID}); err != nil || status.Status != session.GateUnknown {
		t.Fatalf("status after reopen: %+v %v", status, err)
	}
	if _, err := s.execute(g); err == nil || !strings.Contains(err.Error(), "cannot be retried") || s.remote.writes.Load() != 1 {
		t.Fatalf("unknown gate retried: %v, %d", err, s.remote.writes.Load())
	}
}
