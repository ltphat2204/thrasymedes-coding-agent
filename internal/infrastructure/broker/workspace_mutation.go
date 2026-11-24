package broker

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/infrastructure/session"
)

// Different sessions open the same directory inode independently. Using the
// directory itself avoids lockfile aliases, workspace writes and stale locks.
func (b *Workspace) lockMutations(ctx context.Context) (func(), error) {
	if b.writerLease {
		return func() {}, ctx.Err()
	}
	return b.lockCheckout(ctx, unix.LOCK_EX)
}

// RestrictDelegation applies the child's default-deny scope inside the broker,
// including Code Mode. The parent is paused while its policy is consulted.
func (b *Workspace) RestrictDelegation(parent *Workspace, paths []string, budget *int) error {
	b.parentPolicy, b.childBudget = parent, budget
	b.codeExecutable = parent.codeExecutable
	b.writePaths = make(map[string]bool, len(paths))
	for _, path := range paths {
		if !validPath(path) {
			return errors.New("invalid delegated edit path")
		}
		b.writePaths[path] = true
	}
	return nil
}

func (b *Workspace) LeaseDelegated(ctx context.Context) (func(), error) {
	mode := unix.LOCK_SH
	if len(b.writePaths) > 0 {
		mode = unix.LOCK_EX
	}
	release, err := b.lockCheckout(ctx, mode)
	if err != nil {
		return nil, err
	}
	b.writerLease = mode == unix.LOCK_EX
	return func() { b.writerLease = false; release() }, nil
}

func LockWorkspaceMutation(ctx context.Context, path string, expected os.FileInfo) (func(), error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, errors.New("could not open workspace for mutation")
	}
	defer root.Close()
	return lockCheckout(ctx, root, expected, unix.LOCK_EX)
}

func (b *Workspace) lockCheckout(ctx context.Context, mode int) (func(), error) {
	return lockCheckout(ctx, b.workspace, nil, mode)
}

func lockCheckout(ctx context.Context, root *os.Root, expected os.FileInfo, mode int) (func(), error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, errors.New("could not lock the selected workspace")
	}
	if expected != nil {
		actual, err := dir.Stat()
		if err != nil || !os.SameFile(expected, actual) {
			_ = dir.Close()
			return nil, errors.New("workspace identity changed before mutation")
		}
	}
	timer := time.NewTicker(25 * time.Millisecond)
	defer timer.Stop()
	for ctx.Err() == nil {
		err = unix.Flock(int(dir.Fd()), mode|unix.LOCK_NB)
		if err == nil {
			return func() { _ = dir.Close() }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			break
		}
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
	}
	dir.Close()
	return nil, errors.New("could not lock the selected workspace or operation cancelled")
}

func (b *Workspace) Undo(ctx context.Context, log *session.Log, id string) error {
	if log.Header.WorkspaceMode == session.WorkspaceWorktree {
		return errors.New("undo is only available in direct mode")
	}
	unlock, err := b.lockMutations(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	checkpoints, err := log.Checkpoints()
	if err != nil {
		return err
	}
	var path string
	for _, cp := range checkpoints {
		if cp.ID == id {
			path = cp.Path
			break
		}
	}
	if path == "" {
		return errors.New("checkpoint not found in the owning session")
	}
	change := session.WorkspaceChanges(checkpoints)[path]
	if change.Problem != "" {
		return errors.New("checkpoint path has " + change.Problem + "; inspect it manually")
	}
	latest := change.Latest
	if latest.ID != id {
		return errors.New("undo requires the newest unreverted completed checkpoint for this path")
	}
	parent, name, err := b.checkedParent(path)
	if err != nil {
		return errors.New(staleEdit)
	}
	defer parent.Close()
	before, file, dir, err := readPreimage(parent, name)
	if err != nil || session.Snapshot(before, file.Mode().Perm(), file) != latest.Edit.After || session.IdentifyFile(dir) != latest.Edit.Parent {
		return errors.New(staleEdit)
	}
	var intent string
	proposal := edit{path: path, before: before, after: latest.Edit.Before.Bytes, file: file, parent: dir}
	refusal, err := b.publish(ctx, parent, proposal, latest.Edit.Before.Mode, func(change session.Transition) error {
		if !b.workspaceStillSelected() {
			return errors.New(staleEdit)
		}
		var err error
		intent, err = log.BeginUndo(id, change)
		return err
	})
	if err != nil {
		return err
	}
	if intent != "" {
		if err := log.FinishUndo(intent, refusal == ""); err != nil {
			return err
		}
	}
	if refusal != "" {
		return errors.New(refusal)
	}
	return nil
}
