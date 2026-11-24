package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"thrasymedes/internal/infrastructure/session"
)

type commitGit struct{ workspace string }

type commitCheckout struct {
	Workspace string               `json:"workspace"`
	GitDir    string               `json:"git_dir"`
	CommonDir string               `json:"common_dir"`
	GitID     session.FileIdentity `json:"git_dir_identity"`
	CommonID  session.FileIdentity `json:"common_dir_identity"`
	ObjectsID session.FileIdentity `json:"objects_identity"`
	Base      string               `json:"base_commit"`
	Branch    string               `json:"branch,omitempty"` // empty means detached HEAD
	Index     string               `json:"index_sha256"`
}

func (g commitGit) command(ctx context.Context, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/git", append([]string{
		"--no-optional-locks", "--no-replace-objects", "--literal-pathspecs",
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.splitIndex=false",
		"-c", "index.sparse=false", "-c", "commit.gpgSign=false", "-c", "maintenance.auto=false",
	}, args...)...)
	cmd.Dir = g.workspace
	cmd.Env = append([]string{"LC_ALL=C", "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_NO_LAZY_FETCH=1", "GIT_GRAFT_FILE=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=", "GIT_CEILING_DIRECTORIES=" + filepath.Dir(g.workspace)}, env...)
	return cmd
}

func (g commitGit) run(ctx context.Context, env []string, input string, args ...string) (string, error) {
	cmd := g.command(ctx, env, args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	return string(out), err
}

func (g commitGit) inspect(ctx context.Context) (commitCheckout, []byte, error) {
	var c commitCheckout
	layout, err := g.run(ctx, nil, "", "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir", "--show-ref-format")
	parts := strings.Split(strings.TrimSuffix(layout, "\n"), "\n")
	if err != nil || len(parts) != 4 || parts[0] != g.workspace || strings.ContainsAny(parts[2], ":\"") {
		return c, nil, errors.New("commit proposals require a Git checkout root with ordinary local metadata paths")
	}
	if parts[3] == "--show-ref-format" {
		// Older Git echoes an unrecognized rev-parse option. Such Git
		// only supports files refs, but still refuse an unknown extension.
		format, err := g.run(ctx, nil, "", "config", "--get", "extensions.refStorage")
		if gitExit(err, 1) || (err == nil && format == "files\n") {
			parts[3] = "files"
		}
	}
	if parts[3] != "files" {
		return c, nil, errors.New("commit proposals require Git's files ref format")
	}
	c.Workspace, c.GitDir, c.CommonDir = g.workspace, parts[1], parts[2]
	for _, entry := range []struct {
		path string
		id   *session.FileIdentity
	}{{c.GitDir, &c.GitID}, {c.CommonDir, &c.CommonID}, {filepath.Join(c.CommonDir, "objects"), &c.ObjectsID}} {
		info, err := os.Lstat(entry.path)
		if err != nil || !info.IsDir() || !filepath.IsAbs(entry.path) {
			return c, nil, errors.New("cannot verify Git metadata directory identity")
		}
		*entry.id = session.IdentifyFile(info)
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "REBASE_HEAD", "rebase-apply", "rebase-merge", "sequencer", "BISECT_START"} {
		if _, err := os.Lstat(filepath.Join(c.GitDir, name)); !errors.Is(err, os.ErrNotExist) {
			return c, nil, errors.New("cannot commit a work unit while another Git operation is in progress")
		}
	}
	base, err := g.run(ctx, nil, "", "rev-parse", "--verify", "HEAD^{commit}")
	c.Base = strings.TrimSuffix(base, "\n")
	if err != nil || !validObjectID(c.Base) {
		return c, nil, errors.New("commit proposals require a valid current base commit")
	}
	head, err := g.run(ctx, nil, "", "symbolic-ref", "--quiet", "--no-recurse", "HEAD")
	if err == nil {
		c.Branch = strings.TrimSuffix(head, "\n")
		if !strings.HasPrefix(c.Branch, "refs/heads/") || strings.ContainsAny(c.Branch, "\r\n\x00") {
			return c, nil, errors.New("cannot identify the checked-out branch")
		}
		if _, err := g.run(ctx, nil, "", "check-ref-format", c.Branch); err != nil {
			return c, nil, errors.New("invalid checked-out branch ref")
		}
		if _, err := g.run(ctx, nil, "", "symbolic-ref", "--quiet", "--no-recurse", c.Branch); !gitExit(err, 1) {
			return c, nil, errors.New("symbolic branch aliases are not supported")
		}
	} else if !gitExit(err, 1) {
		return c, nil, errors.New("cannot identify HEAD")
	}
	shared, err := g.run(ctx, nil, "", "rev-parse", "--shared-index-path")
	if err != nil || shared != "" {
		return c, nil, errors.New("cannot verify a standalone Git index; split indexes are not supported")
	}
	f, err := os.OpenFile(filepath.Join(c.GitDir, "index"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return c, nil, errors.New("cannot read the current Git index")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return c, nil, errors.New("unsupported Git index")
	}
	index, err := io.ReadAll(io.LimitReader(f, (64<<20)+1))
	if err != nil || int64(len(index)) != info.Size() {
		return c, nil, errors.New("could not snapshot the Git index")
	}
	c.Index = fmt.Sprintf("%x", sha256.Sum256(index))
	return c, index, nil
}

func gitExit(err error, status int) bool {
	var e *exec.ExitError
	return errors.As(err, &e) && e.ExitCode() == status
}

type commitEdit struct {
	Path   string
	Before session.FileState
	After  session.FileState
	Parent session.FileIdentity
	Stage  string
}

func (e commitEdit) mode() string {
	if e.After.Mode&0100 != 0 {
		return "100755"
	}
	return "100644"
}

func (g commitGit) attributableEdits(ctx context.Context, c commitCheckout, checkpoints []session.Checkpoint) ([]commitEdit, error) {
	var edits []commitEdit
	for path, change := range session.WorkspaceChanges(checkpoints) {
		if change.Problem != "" {
			return nil, errors.New("cannot commit unknown or ambiguous edits")
		}
		first, last := change.First.Edit, change.Latest.Edit
		if first.Before.Bytes == last.After.Bytes && first.Before.Mode == last.After.Mode {
			continue
		}
		edits = append(edits, commitEdit{path, first.Before, last.After, last.Parent, string(first.Staged)})
	}
	if len(edits) == 0 {
		return nil, errors.New("no attributable changes to commit")
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].Path < edits[j].Path })
	for _, e := range edits {
		mixed := fmt.Errorf("cannot commit %q: affected path overlaps staged, untracked or pre-existing work", e.Path)
		if e.Before.Mode != e.After.Mode {
			return nil, fmt.Errorf("cannot commit %q: unreviewed permission change", e.Path)
		}
		before, err := g.hash(ctx, nil, e.Before.Bytes, false)
		if err != nil {
			return nil, err
		}
		base, err := g.run(ctx, nil, "", "ls-tree", "-z", c.Base, "--", e.Path)
		if err != nil || base != e.mode()+" blob "+before+"\t"+e.Path+"\x00" {
			return nil, mixed
		}
		stage, err := g.run(ctx, nil, "", "ls-files", "--stage", "-z", "--", e.Path)
		if err != nil || stage != e.Stage || stage != e.mode()+" "+before+" 0\t"+e.Path+"\x00" {
			return nil, mixed
		}
		flags, err := g.run(ctx, nil, "", "ls-files", "--debug", "--", e.Path)
		if err != nil || !strings.HasSuffix(flags, "\tflags: 0\n") {
			return nil, fmt.Errorf("cannot commit %q: unsupported Git index flags", e.Path)
		}
	}
	return edits, verifyCommitFiles(g.workspace, edits)
}

func verifyCommitFiles(workspace string, edits []commitEdit) error {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, e := range edits {
		if !matchesCommitFile(root, e) {
			return fmt.Errorf("cannot commit %q: reviewed file or parent drifted (possible overlapping edit)", e.Path)
		}
	}
	return nil
}

func matchesCommitFile(root *os.Root, e commitEdit) bool {
	dir := filepath.Dir(e.Path)
	for component := dir; component != "."; component = filepath.Dir(component) {
		info, err := root.Lstat(component)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	parent, err := root.Stat(dir)
	if err != nil || session.IdentifyFile(parent) != e.Parent {
		return false
	}
	f, err := root.OpenFile(e.Path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode() != e.After.Mode || session.IdentifyFile(info) != e.After.File {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(e.After.Bytes))+1))
	return err == nil && string(data) == e.After.Bytes
}

func (g commitGit) hash(ctx context.Context, env []string, contents string, write bool) (string, error) {
	args := []string{"hash-object", "--no-filters", "--stdin"}
	if write {
		args = append(args, "-w")
	}
	out, err := g.run(ctx, env, contents, args...)
	id := strings.TrimSuffix(out, "\n")
	if err != nil || !validObjectID(id) {
		return "", errors.New("could not hash reviewed file bytes")
	}
	return id, nil
}

type commitCandidate struct {
	dir, tree, nextIndex, entries string
	edits                         []commitEdit
}

func (g commitGit) candidate(ctx context.Context, c commitCheckout, index []byte, edits []commitEdit) (result commitCandidate, err error) {
	dir, err := os.MkdirTemp("", "thras-commit-")
	if err != nil {
		return result, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	objects := filepath.Join(dir, "objects")
	if err := os.Mkdir(objects, 0700); err != nil {
		return result, err
	}
	env := []string{"GIT_OBJECT_DIRECTORY=" + objects, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(c.CommonDir, "objects")}
	var entries strings.Builder
	for _, e := range edits {
		id, err := g.hash(ctx, env, e.After.Bytes, true)
		if err != nil {
			return result, err
		}
		fmt.Fprintf(&entries, "%s %s\t%s\x00", e.mode(), id, e.Path)
	}
	entryData := entries.String()
	tree, err := g.buildTree(ctx, c.Base, filepath.Join(dir, "tree-index"), env, entryData)
	if err != nil {
		return result, err
	}
	next := filepath.Join(dir, "next-index")
	if err := os.WriteFile(next, index, 0600); err != nil {
		return result, err
	}
	if err := g.updateIndex(ctx, next, env, entryData); err != nil {
		return result, err
	}
	return commitCandidate{dir, tree, next, entryData, edits}, nil
}

func (g commitGit) updateIndex(ctx context.Context, index string, env []string, entries string) error {
	env = append(append([]string(nil), env...), "GIT_INDEX_FILE="+index)
	if _, err := g.run(ctx, env, entries, "update-index", "-z", "--index-info"); err != nil {
		return errors.New("could not build a private index from reviewed entries")
	}
	return nil
}

func (g commitGit) buildTree(ctx context.Context, base, index string, env []string, entries string) (string, error) {
	indexEnv := append(append([]string(nil), env...), "GIT_INDEX_FILE="+index)
	if _, err := g.run(ctx, indexEnv, "", "read-tree", base); err != nil {
		return "", errors.New("could not initialize a private index from the base tree")
	}
	if err := g.updateIndex(ctx, index, env, entries); err != nil {
		return "", err
	}
	out, err := g.run(ctx, indexEnv, "", "write-tree")
	tree := strings.TrimSuffix(out, "\n")
	if err != nil || !validObjectID(tree) {
		return "", errors.New("could not write or verify the exact candidate tree")
	}
	return tree, nil
}

func (g commitGit) publishCommit(ctx context.Context, log *session.Log, gate session.Gate, action commitAction, candidate commitCandidate, verify func() error) error {
	c := action.Checkout
	index := filepath.Join(c.GitDir, "index")
	lock := index + ".lock"
	indexInfo, err := os.Lstat(index)
	if err != nil || !indexInfo.Mode().IsRegular() {
		return errors.New("cannot verify the live Git index")
	}
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, indexInfo.Mode().Perm())
	if err != nil {
		return errors.New("cannot lock the Git index; another Git operation may be running")
	}
	defer f.Close()
	locked, err := f.Stat()
	if err != nil {
		return err
	}
	ownsLock := func() bool {
		live, err := os.Lstat(lock)
		return err == nil && os.SameFile(locked, live)
	}
	defer func() {
		if ownsLock() {
			_ = os.Remove(lock)
		}
	}()
	if err := verify(); err != nil {
		return err
	}
	next, err := os.Open(candidate.nextIndex)
	if err != nil {
		return err
	}
	defer next.Close()
	if _, err := io.Copy(f, next); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if gate.Status == session.GatePending {
		if err := log.DecideGate(gate.ID, CommitGate, gate.Fingerprint, true); err != nil {
			return err
		}
	}
	finish, err := log.StartGate(gate.ID, CommitGate, gate.Fingerprint)
	if err != nil {
		return err
	}
	failed := func(err error) error {
		if recordErr := finish(CommitOutcome{Error: err.Error()}); recordErr != nil {
			return errors.Join(err, recordErr)
		}
		return err
	}
	// Only now write objects in the repository. Rebuild rather than allowing
	// the live index or worktree (including clean filters) to supply any bytes.
	for _, edit := range candidate.edits {
		if _, err := g.hash(ctx, nil, edit.After.Bytes, true); err != nil {
			return failed(err)
		}
	}
	tree, err := g.buildTree(ctx, c.Base, filepath.Join(candidate.dir, "publish-index"), nil, candidate.entries)
	if err != nil || tree != candidate.tree {
		return failed(errors.New("repository tree differs from the approved candidate"))
	}
	out, err := g.run(ctx, nil, action.Message, "commit-tree", tree, "-p", c.Base, "-F", "-")
	commit := strings.TrimSuffix(out, "\n")
	if err != nil || !validObjectID(commit) {
		return failed(errors.New("could not create the commit object; configure user.name and user.email in this repository"))
	}
	raw, err := g.run(ctx, nil, "", "cat-file", "commit", commit)
	headers, message, delimiter := strings.Cut(raw, "\n\n")
	if err != nil || !delimiter || message != action.Message || !strings.HasPrefix(headers, "tree "+tree+"\nparent "+c.Base+"\n") {
		return failed(errors.New("commit object differs from the approved message, tree or base"))
	}
	// A prepared update of HEAD locks HEAD and (if attached) its referent.
	// Recheck the symbolic branch under that lock, not merely its old OID:
	// a concurrent switch to another branch at the same OID must not pass.
	tx, err := g.prepareCommitRef(ctx, c.Base, commit)
	if err != nil {
		return failed(err)
	}
	defer tx.close()
	refLocks := []string{filepath.Join(c.GitDir, "HEAD.lock")}
	if c.Branch != "" {
		refLocks = append(refLocks, filepath.Join(c.CommonDir, c.Branch)+".lock")
	}
	for _, path := range refLocks {
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			return failed(errors.New("cannot verify that Git locked the approved HEAD and branch"))
		}
	}
	if err := verify(); err != nil {
		return failed(err)
	}
	if !ownsLock() || ctx.Err() != nil {
		return failed(errors.New("Git index lock lost or commit canceled before publication"))
	}
	// Git cannot atomically publish a ref and an index together. Once the
	// ref update is attempted, any uncertain or partial result stays UNKNOWN.
	if err := tx.send("commit"); err != nil {
		return errors.New("commit outcome unknown: Git did not confirm the ref update; inspect Git before continuing")
	}
	if !ownsLock() || os.Rename(lock, index) != nil {
		return errors.New("commit outcome unknown: ref updated but index publication could not be confirmed; inspect Git before continuing")
	}
	return finish(CommitOutcome{Commit: commit})
}

type commitRef struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func (g commitGit) prepareCommitRef(ctx context.Context, base, commit string) (*commitRef, error) {
	cmd := g.command(ctx, nil, "update-ref", "-m", "thras: approved work unit", "--stdin")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	tx := &commitRef{cmd, in, bufio.NewReader(out)}
	if tx.send("start") != nil || tx.send("update HEAD "+commit+" "+base+"\nprepare") != nil {
		tx.close()
		return nil, errors.New("could not lock and compare the approved Git ref")
	}
	return tx, nil
}

func (t *commitRef) send(command string) error {
	if _, err := io.WriteString(t.in, command+"\n"); err != nil {
		return err
	}
	label := command[strings.LastIndex(command, "\n")+1:]
	reply, err := t.out.ReadSlice('\n')
	if err != nil || !bytes.Equal(reply, []byte(label+": ok\n")) {
		return errors.New("Git did not acknowledge reference transaction command")
	}
	return nil
}

func (t *commitRef) close() {
	_ = t.in.Close() // EOF aborts an uncommitted reference transaction.
	_ = t.cmd.Wait()
}
