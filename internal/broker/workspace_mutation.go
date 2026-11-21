package broker

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/session"
)

// Different sessions open the same directory inode independently. Using the
// directory itself avoids lockfile aliases, workspace writes and stale locks.
func (b *Workspace) lockMutations(ctx context.Context) (func(), error) {
	dir, err := b.workspace.Open(".")
	if err != nil {
		return nil, errors.New("could not lock the selected workspace")
	}
	timer := time.NewTicker(25 * time.Millisecond)
	defer timer.Stop()
	for ctx.Err() == nil {
		err = unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB)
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
	var latest session.Checkpoint
	for _, cp := range checkpoints {
		if cp.Path != path {
			continue
		}
		switch cp.Status {
		case "unknown", "undo unknown":
			return errors.New("path has an unknown outcome; inspect it manually")
		case "completed":
			if latest.ID != "" && (latest.Edit.After != cp.Edit.Before || latest.Edit.Parent != cp.Edit.Parent) {
				return errors.New("checkpoint path has ambiguous intervening changes; inspect it manually")
			}
			latest = cp
		}
	}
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
