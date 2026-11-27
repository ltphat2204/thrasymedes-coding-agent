// Package workspace owns standalone exact-directory inspection and checkpoint
// restoration. Model tools retain the agent's shared prepared-action policy.
package workspace

import (
	"context"
	"errors"
	"io"

	"thrasymedes/internal/domain/project"
	values "thrasymedes/internal/domain/session"
	core "thrasymedes/internal/usecase/session"
)

type Project = project.Project
type ProjectPackage = project.Package

// Request selects the exact directory (the current directory when empty).
// SessionID is required for diff and checkpoints, and selects a session's
// managed worktree for other read operations. It never discovers a Git root.
type Request struct {
	Workspace, SessionID string
	OpenAIKey            string // Redaction only, not authentication.
}

// Checkpoint exposes journaled edit status without private before/after bytes.
type Checkpoint struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

// UndoRecorder is called inside atomic publication: intent precedes the effect;
// completion follows it. An interrupted publication remains unknown.
type UndoRecorder interface {
	BeginUndo(string, values.Transition) (string, error)
	FinishUndo(string, bool) error
}

type UndoJournal interface {
	UndoRecorder
	Close() error
	Metadata() values.Header
	Checkpoints() ([]values.Checkpoint, error)
}

type Workspace interface {
	Close() error
	GitStatus(context.Context) (string, error)
	LockMutations(context.Context) (func(), error)
	RestoreCheckpoint(context.Context, values.Checkpoint, UndoRecorder) error
}

// Dependencies reuse the session identity and journal runtime. No resolver may
// substitute enclosing-workspace discovery for ExactWorkspace. Diff is an
// explicit transition until ticket 05 moves its review/display orchestration.
type Dependencies struct {
	ExactWorkspace     func(string) (string, error)
	Identify           func(string) (core.WorkspaceIdentity, error)
	InspectCheckpoints func(string, core.WorkspaceIdentity) (values.Header, []values.Checkpoint, error)
	OpenJournal        func(string, core.WorkspaceIdentity) (UndoJournal, error)
	OpenWorkspace      func(string, *values.Header, ...string) (Workspace, error)
	Discover           func(string) (Project, error)
	WriteDiff          func(context.Context, io.Writer, []values.Checkpoint) error
}

func (d Dependencies) inspect(req Request, requireSession bool) (string, Workspace, []values.Checkpoint, error) {
	if requireSession && req.SessionID == "" {
		return "", nil, nil, errors.New("provide a valid session ID")
	}
	if d.ExactWorkspace == nil || d.Identify == nil || d.OpenWorkspace == nil {
		return "", nil, nil, errors.New("workspace dependencies are required")
	}
	path, err := d.ExactWorkspace(req.Workspace)
	if err != nil {
		return "", nil, nil, err
	}
	identity, err := d.Identify(path)
	if err != nil {
		return "", nil, nil, err
	}
	var header *values.Header
	var checkpoints []values.Checkpoint
	if req.SessionID != "" {
		if d.InspectCheckpoints == nil {
			return "", nil, nil, errors.New("checkpoint inspection is required")
		}
		h, cp, err := d.InspectCheckpoints(req.SessionID, identity)
		if err != nil {
			return "", nil, nil, err
		}
		header, checkpoints = &h, cp
	}
	tools, err := d.OpenWorkspace(path, header, req.OpenAIKey)
	return path, tools, checkpoints, err
}

func DiscoverProject(req Request, d Dependencies) (Project, error) {
	path, tools, _, err := d.inspect(req, false)
	if err != nil {
		return Project{}, err
	}
	defer tools.Close()
	if d.Discover == nil {
		return Project{}, errors.New("project discovery is required")
	}
	return d.Discover(path)
}

func GitStatus(ctx context.Context, req Request, d Dependencies) (string, error) {
	_, tools, _, err := d.inspect(req, false)
	if err != nil {
		return "", err
	}
	defer tools.Close()
	return tools.GitStatus(ctx)
}

func ListCheckpoints(req Request, d Dependencies) ([]Checkpoint, error) {
	_, tools, checkpoints, err := d.inspect(req, true)
	if err != nil {
		return nil, err
	}
	defer tools.Close()
	out := make([]Checkpoint, 0, len(checkpoints))
	for _, cp := range checkpoints {
		out = append(out, Checkpoint{ID: cp.ID, Path: cp.Path, Status: cp.Status})
	}
	return out, nil
}

func WriteDiff(ctx context.Context, req Request, w io.Writer, d Dependencies) error {
	_, tools, checkpoints, err := d.inspect(req, true)
	if err != nil {
		return err
	}
	defer tools.Close()
	if d.WriteDiff == nil {
		return errors.New("workspace diff capability is required")
	}
	return d.WriteDiff(ctx, w, checkpoints)
}

type UndoRequest struct {
	Workspace, CheckpointID string
	OpenAIKey               string
}

func UndoCheckpoint(ctx context.Context, req UndoRequest, d Dependencies) error {
	id, err := values.CheckpointOwner(req.CheckpointID)
	if err != nil {
		return err
	}
	if d.ExactWorkspace == nil || d.Identify == nil || d.OpenJournal == nil || d.OpenWorkspace == nil {
		return errors.New("workspace undo dependencies are required")
	}
	path, err := d.ExactWorkspace(req.Workspace)
	if err != nil {
		return err
	}
	identity, err := d.Identify(path)
	if err != nil {
		return err
	}
	log, err := d.OpenJournal(id, identity)
	if err != nil {
		return err
	}
	defer log.Close()
	header := log.Metadata()
	tools, err := d.OpenWorkspace(path, &header, req.OpenAIKey)
	if err != nil {
		return err
	}
	defer tools.Close()
	if header.WorkspaceMode == values.WorkspaceWorktree {
		return errors.New("undo is only available in direct mode")
	}
	unlock, err := tools.LockMutations(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	checkpoints, err := log.Checkpoints()
	if err != nil {
		return err
	}
	latest, err := EligibleUndo(checkpoints, req.CheckpointID)
	if err != nil {
		return err
	}
	return tools.RestoreCheckpoint(ctx, latest, log)
}

// EligibleUndo decides attribution using durable outcomes, never live bytes.
// The caller holds the owner journal and mutation lease until publication ends.
func EligibleUndo(checkpoints []values.Checkpoint, id string) (values.Checkpoint, error) {
	var path string
	for _, cp := range checkpoints {
		if cp.ID == id {
			path = cp.Path
			break
		}
	}
	if path == "" {
		return values.Checkpoint{}, errors.New("checkpoint not found in the owning session")
	}
	change := values.WorkspaceChanges(checkpoints)[path]
	if change.Problem != "" {
		return values.Checkpoint{}, errors.New("checkpoint path has " + change.Problem + "; inspect it manually")
	}
	if change.Latest.ID != id {
		return values.Checkpoint{}, errors.New("undo requires the newest unreverted completed checkpoint for this path")
	}
	return change.Latest, nil
}
