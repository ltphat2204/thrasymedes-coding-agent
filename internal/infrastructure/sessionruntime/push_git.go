package sessionruntime

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	core "thrasymedes/internal/usecase/session"
)

var (
	githubPushURL    = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+\.git$`)
	loosePushObject  = regexp.MustCompile(`^objects/[0-9a-f]{2}/[0-9a-f]{38}$`)
	packedPushObject = regexp.MustCompile(`^objects/pack/pack-[0-9a-f]{40}\.(pack|idx)$`)
	pushObjectDir    = regexp.MustCompile(`^objects/(pack|[0-9a-f]{2})$`)
)

func pushOID(s string) bool { return len(s) == 40 && validObjectID(s) }

func validGitHubPushURL(s string) bool {
	if !githubPushURL.MatchString(s) {
		return false
	}
	parts := strings.Split(s, "/")
	repo := strings.TrimSuffix(parts[4], ".git")
	return repo != "" && repo != "." && repo != ".."
}

type pushAction = core.PushAction

type pushGit struct{ dir string }

// pushRepository binds the private snapshot and transport, never gate policy.
type pushRepository struct {
	git           pushGit
	admin, common string
	remote        pushTransport
}
type pushTransport interface {
	observe(context.Context, pushGit, string, string) (string, error)
	publish(context.Context, pushGit, pushAction) error
}

func (p *pushRepository) Close() error { return os.RemoveAll(p.git.dir) }
func (p *pushRepository) Snapshot(ctx context.Context, branch string) (core.PushAction, error) {
	return p.git.snapshot(ctx, p.admin, p.common, branch)
}
func (p *pushRepository) Observe(ctx context.Context, target, branch string) (string, error) {
	return p.remote.observe(ctx, p.git, target, branch)
}
func (p *pushRepository) IsAncestor(ctx context.Context, base, head string) (bool, error) {
	_, err := p.git.run(ctx, "merge-base", "--is-ancestor", base, head)
	if gitExit(err, 1) {
		return false, nil
	}
	return err == nil, err
}
func (p *pushRepository) Outgoing(ctx context.Context, head, base string) ([]string, error) {
	return p.git.outgoing(ctx, head, base)
}
func (p *pushRepository) Publish(ctx context.Context, action core.PushAction) error {
	return p.remote.publish(ctx, p.git, action)
}

func newPushGit(ctx context.Context) (pushGit, error) {
	dir, err := os.MkdirTemp("", "thras-push-")
	if err != nil {
		return pushGit{}, err
	}
	git := pushGit{dir}
	// Minimal bare layout; do not use init templates (even a system template).
	for _, subdir := range []string{"objects", "refs", "hooks"} {
		if err = os.Mkdir(filepath.Join(dir, subdir), 0700); err != nil {
			break
		}
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/unused\n"), 0600)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "config"), []byte("[core]\n repositoryformatversion = 0\n bare = true\n"), 0600)
	}
	if err == nil {
		_, err = git.run(ctx, "rev-parse", "--is-bare-repository")
	}
	if err != nil {
		os.RemoveAll(dir)
		return pushGit{}, err
	}
	return git, nil
}

func (g pushGit) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/git", append([]string{"--git-dir=" + g.dir,
		"-c", "core.hooksPath=" + filepath.Join(g.dir, "hooks"), "-c", "http.followRedirects=false", "-c", "http.sslVerify=true",
		"-c", "credential.helper=", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
	}, args...)...)
	cmd.Dir = g.dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + g.dir, "XDG_CONFIG_HOME=" + g.dir,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_ATTR_NOSYSTEM=1",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=https"}
	return cmd
}

func pushGitOutput(cmd *exec.Cmd, operation string) ([]byte, error) {
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("isolated Git %s failed: %w", operation, err)
	}
	return data, nil
}

func (g pushGit) run(ctx context.Context, args ...string) ([]byte, error) {
	return pushGitOutput(g.command(ctx, args...), args[0])
}

func pushRoot(path string) (*os.Root, error) {
	if st, err := os.Lstat(path); err != nil || !st.IsDir() {
		return nil, errors.New("push requires a verified Git checkout")
	}
	return os.OpenRoot(path)
}

func copyPushFile(root *os.Root, name, destination string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("unsupported Git metadata or object file")
	}
	src, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer src.Close()
	actual, err := src.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return errors.New("Git data changed during snapshot")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	dst, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

func (g pushGit) snapshot(ctx context.Context, adminPath, commonPath, branch string) (action pushAction, err error) {
	action.Branch = branch
	// Validate the literal fully qualified branch; check-ref-format --branch
	// expands @{-N}, which is not appropriate for an exact destination.
	if strings.HasPrefix(branch, "-") || branch == "HEAD" {
		return action, errors.New("invalid destination branch")
	}
	if _, err := g.run(ctx, "check-ref-format", "refs/heads/"+branch); err != nil {
		return action, errors.New("invalid destination branch")
	}
	admin, err := pushRoot(adminPath)
	if err != nil {
		return action, err
	}
	defer admin.Close()
	common, err := pushRoot(commonPath)
	if err != nil {
		return action, err
	}
	defer common.Close()
	// Never load checkout configuration into the isolated Git repository.
	// Parse a private copy only as data, explicitly without includes.
	config := filepath.Join(g.dir, "source-config")
	if err := copyPushFile(common, "config", config); err != nil {
		return action, err
	}
	raw, err := g.run(ctx, "config", "--file", config, "--no-includes", "--null", "--list")
	if err != nil {
		return action, err
	}
	var targets []string
	for _, entry := range strings.Split(string(raw), "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		switch {
		case key == "remote.origin.url":
			targets = append(targets, value)
		case key == "remote.origin.fetch": // not used
		case strings.HasPrefix(key, "remote.origin."), strings.HasPrefix(key, "url."), strings.HasPrefix(key, "credential."),
			strings.HasPrefix(key, "include."), strings.HasPrefix(key, "includeif."), strings.HasPrefix(key, "extensions."):
			return action, errors.New("unsupported Git remote, helper, rewrite, include, or repository extension")
		}
	}
	if len(targets) != 1 || !validGitHubPushURL(targets[0]) {
		return action, errors.New("origin must be exactly one https://github.com/OWNER/REPO.git URL")
	}
	action.Target = targets[0]
	if err := copyPushFile(admin, "HEAD", filepath.Join(g.dir, "source-head")); err != nil {
		return action, err
	}
	data, err := os.ReadFile(filepath.Join(g.dir, "source-head"))
	if err != nil {
		return action, err
	}
	source, ok := strings.CutPrefix(strings.TrimSuffix(string(data), "\n"), "ref: refs/heads/")
	if !ok {
		return action, errors.New("push requires an attached local branch")
	}
	action.SourceBranch = "refs/heads/" + source
	if _, err := g.run(ctx, "check-ref-format", action.SourceBranch); err != nil {
		return action, errors.New("invalid local branch")
	}
	// Resolve only the HEAD branch, with neither symref chains nor replace refs.
	// Check each ancestor explicitly so a source refs symlink is not followed.
	parts := strings.Split(action.SourceBranch, "/")
	for i := 1; i < len(parts); i++ {
		st, err := common.Lstat(strings.Join(parts[:i], "/"))
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil || !st.IsDir() {
			return action, errors.New("unsupported source ref directory")
		}
	}
	ref := filepath.Join(g.dir, "source-ref")
	if err := copyPushFile(common, action.SourceBranch, ref); err == nil {
		data, err := os.ReadFile(ref)
		if err != nil {
			return action, err
		}
		action.Head = strings.TrimSuffix(string(data), "\n")
	} else if errors.Is(err, fs.ErrNotExist) {
		packed := filepath.Join(g.dir, "source-packed-refs")
		if err := copyPushFile(common, "packed-refs", packed); err != nil {
			return action, err
		}
		data, err := os.ReadFile(packed)
		if err != nil {
			return action, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			oid, name, _ := strings.Cut(line, " ")
			if name == action.SourceBranch {
				if action.Head != "" || !pushOID(oid) {
					return action, errors.New("invalid packed branch")
				}
				action.Head = oid
			}
		}
	} else {
		return action, err
	}
	if !pushOID(action.Head) {
		return action, errors.New("local branch does not name a SHA-1 commit")
	}

	// Import only ordinary loose and packed objects. No alternates, shallow
	// boundaries, grafts, promisor state, replace refs, config, or hooks.
	if st, err := common.Lstat("objects"); err != nil || !st.IsDir() {
		return action, errors.New("unsupported Git objects directory")
	}
	if err := fs.WalkDir(common.FS(), "objects", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "objects" && !d.IsDir() {
			return errors.New("unsupported Git objects directory")
		}
		if d.IsDir() {
			if name == "objects" || pushObjectDir.MatchString(name) {
				return nil
			}
			return fs.SkipDir
		}
		if loosePushObject.MatchString(name) || packedPushObject.MatchString(name) {
			return copyPushFile(common, name, filepath.Join(g.dir, filepath.FromSlash(name)))
		}
		return nil
	}); err != nil {
		return action, err
	}
	// Check imported object identities before contacting a remote or trusting
	// an object ID from a review receipt. Reject incomplete histories as well.
	if _, err := g.run(ctx, "fsck", "--full", "--strict", "--no-reflogs", action.Head); err != nil {
		return action, err
	}
	kind, err := g.run(ctx, "cat-file", "-t", action.Head)
	if err != nil || string(kind) != "commit\n" {
		return action, errors.New("local branch does not name a commit")
	}
	return action, nil
}

func (g pushGit) outgoing(ctx context.Context, head, base string) ([]string, error) {
	args := []string{"rev-list", "--topo-order", "--reverse", head}
	if base != "" {
		args = append(args, "^"+base)
	}
	raw, err := g.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(raw)), nil
}

type githubPush struct{}

func (githubPush) command(ctx context.Context, g pushGit, target string, args ...string) (*exec.Cmd, error) {
	if !validGitHubPushURL(target) {
		return nil, errors.New("unsupported push destination")
	}
	cmd := g.command(ctx, args...)
	// Opt-in token, scoped to the exact validated GitHub URL, never argv or
	// persistent Git config. Do not consult keychains, netrc, or Git helpers.
	if token := os.Getenv("THRAS_GITHUB_TOKEN"); token != "" {
		if strings.ContainsAny(token, "\r\n") {
			return nil, errors.New("invalid GitHub token")
		}
		credential := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http."+target+".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+credential)
	}
	return cmd, nil
}

type pushCommand func(context.Context, pushGit, string, ...string) (*exec.Cmd, error)

func (r githubPush) observe(ctx context.Context, g pushGit, target, branch string) (string, error) {
	return observePush(ctx, g, r.command, target, branch)
}

func observePush(ctx context.Context, g pushGit, command pushCommand, target, branch string) (string, error) {
	ref := "refs/heads/" + branch
	cmd, err := command(ctx, g, target, "ls-remote", "--refs", "--", target, ref)
	if err != nil {
		return "", err
	}
	data, err := pushGitOutput(cmd, "branch observation")
	if err != nil || len(data) == 0 {
		return "", err
	}
	base, got, ok := strings.Cut(string(data), "\t")
	if !ok || !pushOID(base) || got != ref+"\n" {
		return "", errors.New("unexpected remote branch advertisement")
	}
	// Do not fetch by arbitrary SHA and do not consult local tracking refs.
	cmd, err = command(ctx, g, target, "-c", "fetch.fsckObjects=true", "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--", target, ref+":refs/thras/observed")
	if err != nil {
		return "", err
	}
	if _, err = pushGitOutput(cmd, "branch fetch"); err != nil {
		return "", err
	}
	observed, err := g.run(ctx, "rev-parse", "--verify", "refs/thras/observed^{commit}")
	if err != nil || string(observed) != base+"\n" {
		return "", errors.New("remote branch changed during observation")
	}
	return base, nil
}

func (r githubPush) publish(ctx context.Context, g pushGit, action pushAction) error {
	return publishPush(ctx, g, r.command, action)
}

func publishPush(ctx context.Context, g pushGit, command pushCommand, action pushAction) error {
	ref := "refs/heads/" + action.Branch
	base := action.Base
	if base == "" {
		base = strings.Repeat("0", 40)
	}
	// Only this generated hook can run. Git's pre-push hook receives the old
	// advertised OID; refuse a change between fetch and push. Receive-pack
	// then compares that same OID in the ref transaction. No force/lease flag
	// is involved. Only validated, shell-quoted literals enter the hook.
	if !pushOID(base) || !pushOID(action.Head) {
		return errors.New("invalid push object IDs")
	}
	if _, err := g.run(ctx, "check-ref-format", ref); err != nil {
		return err
	}
	// A legal Git ref can contain shell metacharacters; single-quote it.
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	hook := `#!/bin/sh
IFS=' ' read -r localref localoid remoteref remoteoid extra || exit 1
[ "$localoid" = ` + quote(action.Head) + ` ] && [ "$remoteref" = ` + quote(ref) + ` ] && [ "$remoteoid" = ` + quote(base) + ` ] && [ -z "$extra" ] || exit 1
if IFS= read -r extra; then exit 1; fi
exit 0
`
	if err := os.WriteFile(filepath.Join(g.dir, "hooks", "pre-push"), []byte(hook), 0700); err != nil {
		return err
	}
	cmd, err := command(ctx, g, action.Target, "push", "--porcelain", "--no-follow-tags", "--no-signed", "--recurse-submodules=no", "--", action.Target, action.Head+":"+ref)
	if err != nil {
		return err
	}
	output, err := pushGitOutput(cmd, "push")
	if err != nil {
		return err
	}
	for _, line := range bytes.Split(output, []byte("\n")) {
		if bytes.HasPrefix(line, []byte(" \t"+action.Head+":"+ref+"\t")) || bytes.HasPrefix(line, []byte("*\t"+action.Head+":"+ref+"\t")) {
			return nil
		}
	}
	return errors.New("missing expected push update acknowledgement")
}
