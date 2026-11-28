package sessionruntime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/infrastructure/session"
)

func CanonicalWorkspace(workspace string) (string, error) {
	if workspace == "" {
		return guidance.Workspace("")
	}
	workspace, err := filepath.Abs(workspace)
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil {
		return "", errors.New("could not determine the workspace directory")
	}
	return workspace, nil
}

func headerMode(saved session.Header) string {
	if saved.WorkspaceMode == "" {
		return session.WorkspaceDirect
	}
	return saved.WorkspaceMode
}

func CreateWorktree(ctx context.Context, source string) (saved session.Header, rollback func(), err error) {
	// Require the same conventional layout permitted by the direct broker,
	// then ask Git to confirm this exact directory is the top-level checkout.
	original, err := broker.Open(source, "")
	if err != nil {
		return saved, nil, err
	}
	defer original.Close()
	sourceInfo, err := original.Identity()
	if err != nil {
		return saved, nil, errors.New("could not identify the source workspace")
	}
	gitDir := filepath.Join(source, ".git")
	if info, err := os.Lstat(gitDir); err != nil || !info.IsDir() {
		return saved, nil, errors.New("worktree mode requires a conventional Git checkout with a current commit")
	}
	if info, err := os.Lstat(filepath.Join(gitDir, "worktrees")); (err == nil && !info.IsDir()) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		return saved, nil, errors.New("could not verify the source Git worktree registry")
	}
	deadline := time.Now().Add(2 * time.Minute)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	release, err := broker.LockWorkspaceMutation(ctx, source, sourceInfo)
	if err != nil {
		return saved, nil, err
	}
	defer release()
	git := worktreeGit{dir: source}
	layout, err := git.command(ctx, "rev-parse", "--show-toplevel", "--absolute-git-dir").Output()
	if err != nil || string(layout) != source+"\n"+gitDir+"\n" {
		return saved, nil, errors.New("worktree mode requires the root of a conventional Git checkout")
	}
	head, err := git.command(ctx, "rev-parse", "--verify", "HEAD^{commit}").Output()
	commit := strings.TrimSuffix(string(head), "\n")
	if err != nil || !ValidObjectID(commit) {
		return saved, nil, errors.New("worktree mode requires a valid current Git commit")
	}
	path, err := session.NewWorktreeDirectory(sourceInfo)
	if err != nil {
		return saved, nil, err
	}
	reserved, err := os.Lstat(path)
	if err != nil {
		return saved, nil, errors.New("could not verify the reserved managed checkout")
	}
	branch := filepath.Base(path)
	added := false
	rollback = func() {
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(reserved, current) {
			return
		}
		if !added {
			_ = os.Remove(path) // Only remove the reservation if it is still empty.
			return
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if git.command(cleanup, "worktree", "remove", "--force", "--", path).Run() == nil {
			_ = git.command(cleanup, "update-ref", "-d", "refs/heads/"+branch, commit).Run()
		}
	}
	cleanup := rollback
	defer func() {
		if err != nil {
			cleanup()
		}
	}()
	if err := ctx.Err(); err != nil {
		return saved, nil, err
	}
	// Defer caller cancellation during registration so rollback knows whether Git added it.
	register, stop := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	addErr := git.command(register, "worktree", "add", "--no-checkout", "--no-track", "-b", branch, "--", path, commit).Run()
	stop()
	if addErr != nil {
		return saved, nil, errors.New("could not create the managed Git worktree")
	}
	added = true
	if err := ctx.Err(); err != nil {
		return saved, nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return saved, nil, errors.New("could not open the managed checkout")
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(reserved, info) {
		return saved, nil, errors.New("managed checkout changed during creation")
	}
	registration, err := session.RegisterWorktree(root, filepath.Join(gitDir, "worktrees", branch))
	if err != nil {
		return saved, nil, err
	}
	// read-tree without -u writes only the new, private Git index. Populate
	// the worktree ourselves using raw blobs: checkout-index, checkout and
	// reset could invoke external smudge filters from committed attributes.
	selectedGit := worktreeGit{dir: path}
	if err := selectedGit.command(ctx, "read-tree", commit).Run(); err != nil {
		return saved, nil, errors.New("could not initialize the managed checkout index")
	}
	if err := git.materialize(ctx, root, commit); err != nil {
		return saved, nil, errors.New("could not materialize the committed Git tree")
	}
	device, inode, err := IdentityNumbers(info)
	if err != nil {
		return saved, nil, err
	}
	saved = session.Header{Workspace: path, WorkspaceMode: session.WorkspaceWorktree, ManagedWorktree: registration, Device: device, Inode: inode}
	if err := session.VerifyWorktree(root, saved); err != nil {
		return session.Header{}, nil, err
	}
	return saved, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		release, err := broker.LockWorkspaceMutation(ctx, source, sourceInfo)
		if err == nil {
			defer release()
			cleanup()
		}
	}, nil
}

type worktreeGit struct{ dir string }

func (g worktreeGit) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/git", append([]string{
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.splitIndex=false",
		"-c", "core.sparseCheckout=false", "-c", "index.sparse=false", "-c", "submodule.recurse=false",
		"-c", "worktree.useRelativePaths=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-C", g.dir,
	}, args...)...)
	// Don't pass credentials or caller Git overrides (e.g. GIT_INDEX_FILE).
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"}
	return cmd
}

func ValidObjectID(id string) bool {
	return (len(id) == 40 || len(id) == 64) && strings.Trim(id, "0123456789abcdef") == ""
}

var errGitTree = errors.New("invalid committed Git tree")

func (g worktreeGit) materialize(ctx context.Context, root *os.Root, commit string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	tree := g.command(ctx, "ls-tree", "-rz", "--full-tree", commit)
	listing, err := tree.StdoutPipe()
	if err != nil {
		return err
	}
	if err := tree.Start(); err != nil {
		return err
	}
	defer stopWorktreeGit(tree, cancel)
	blobs := g.command(ctx, "cat-file", "--batch")
	requests, err := blobs.StdinPipe()
	if err != nil {
		return err
	}
	responses, err := blobs.StdoutPipe()
	if err != nil {
		return err
	}
	if err := blobs.Start(); err != nil {
		return err
	}
	defer stopWorktreeGit(blobs, cancel)
	dirs := make(map[string]bool)
	lines := bufio.NewReaderSize(listing, 64*1024)
	response := bufio.NewReader(responses)
	for {
		entry, err := lines.ReadSlice(0)
		if err == io.EOF && len(entry) == 0 {
			break
		}
		if err != nil {
			return errGitTree
		}
		meta, name, ok := strings.Cut(string(entry[:len(entry)-1]), "\t")
		fields := strings.Split(meta, " ")
		if !ok || !checkoutPath(name) || len(fields) != 3 || !ValidObjectID(fields[2]) {
			return errGitTree
		}
		if err := makeTreeParents(root, filepath.Dir(name), dirs); err != nil {
			return err
		}
		switch fields[0] {
		case "160000":
			// Gitlinks are not opened or initialized. An empty directory is
			// the ordinary placeholder for an uninitialized submodule.
			if fields[1] != "commit" {
				return errGitTree
			}
			if err := root.Mkdir(name, 0777); err != nil {
				return err
			}
		case "100644", "100755", "120000":
			if fields[1] != "blob" {
				return errGitTree
			}
			if err := writeTreeBlob(root, name, fields[0], fields[2], requests, response); err != nil {
				return err
			}
		default:
			return errGitTree
		}
	}
	if err := tree.Wait(); err != nil {
		return err
	}
	if err := requests.Close(); err != nil {
		return err
	}
	return blobs.Wait()
}

func stopWorktreeGit(cmd *exec.Cmd, cancel context.CancelFunc) {
	if cmd.ProcessState == nil {
		cancel()
		_ = cmd.Wait()
	}
}

func checkoutPath(name string) bool {
	if !filepath.IsLocal(name) {
		return false
	}
	for _, component := range strings.Split(name, "/") {
		part := strings.TrimRight(component, " .")
		if part == "" || strings.EqualFold(part, ".git") || strings.EqualFold(part, "git~1") {
			return false
		}
	}
	return true
}

func makeTreeParents(root *os.Root, dir string, dirs map[string]bool) error {
	if dir == "." || dirs[dir] {
		return nil
	}
	if err := makeTreeParents(root, filepath.Dir(dir), dirs); err != nil {
		return err
	}
	// An existing but differently spelled name may be a case-insensitive
	// alias, symlink, or the .git pointer; never descend through it.
	if err := root.Mkdir(dir, 0777); err != nil {
		return err
	}
	dirs[dir] = true
	return nil
}

func writeTreeBlob(root *os.Root, name, mode, oid string, requests io.Writer, responses *bufio.Reader) error {
	if _, err := io.WriteString(requests, oid+"\n"); err != nil {
		return err
	}
	line, err := responses.ReadSlice('\n')
	if err != nil {
		return err
	}
	fields := strings.Split(string(line[:len(line)-1]), " ")
	if len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
		return errGitTree
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size < 0 {
		return errGitTree
	}
	if mode == "120000" {
		if size > 4096 {
			return errGitTree
		}
		link := make([]byte, size)
		if _, err := io.ReadFull(responses, link); err != nil {
			return err
		}
		if err := root.Symlink(string(link), name); err != nil {
			return err
		}
	} else {
		perm := os.FileMode(0666)
		if mode == "100755" {
			perm = 0777
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyN(f, responses, size)
		if err := errors.Join(copyErr, f.Close()); err != nil {
			return err
		}
	}
	if end, err := responses.ReadByte(); err != nil || end != '\n' {
		return errGitTree
	}
	return nil
}
