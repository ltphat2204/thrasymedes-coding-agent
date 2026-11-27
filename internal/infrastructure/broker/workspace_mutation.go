package broker

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/infrastructure/session"
	workspacecase "thrasymedes/internal/usecase/workspace"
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

// LockMutations exposes the existing writer lease, not a second lock policy.
func (b *Workspace) LockMutations(ctx context.Context) (func(), error) {
	return b.lockMutations(ctx)
}

// RestoreCheckpoint performs only atomic freshness comparison and publication.
// The use case holds the mutation lease and has selected an eligible checkpoint.
// Intent/completion callbacks remain inside publication so interrupted effects
// retain their unknown outcome. Eligibility is not inferred from filesystem state.
func (b *Workspace) RestoreCheckpoint(ctx context.Context, latest session.Checkpoint, log workspacecase.UndoRecorder) error {
	path, id := latest.Path, latest.ID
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
