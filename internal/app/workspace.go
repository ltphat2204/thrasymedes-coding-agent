package app

import (
	"context"
	"errors"
	"io"
	"os"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/projectintel"
	"thrasymedes/internal/infrastructure/session"
)

// WorkspaceRequest selects the exact directory (the current directory when
// empty). SessionID is required for diff and checkpoint inspection and allows
// the other read operations to open a session's managed worktree.
type WorkspaceRequest struct {
	Workspace, SessionID string
	OpenAIKey            string // Used by the broker for redaction, not authentication.
}

type Project = projectintel.Project
type ProjectPackage = projectintel.Package

// WorkspaceCheckpoint describes a journaled edit without exposing its private
// before/after snapshots.
type WorkspaceCheckpoint struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

func DiscoverProject(req WorkspaceRequest) (Project, error) {
	workspace, tools, _, err := inspectWorkspace(req, false)
	if err != nil {
		return Project{}, err
	}
	defer tools.Close()
	return projectintel.Discover(workspace)
}

func WorkspaceGitStatus(ctx context.Context, req WorkspaceRequest) (string, error) {
	_, tools, _, err := inspectWorkspace(req, false)
	if err != nil {
		return "", err
	}
	defer tools.Close()
	return tools.GitStatus(ctx)
}

func ListWorkspaceCheckpoints(req WorkspaceRequest) ([]WorkspaceCheckpoint, error) {
	_, tools, checkpoints, err := inspectWorkspace(req, true)
	if err != nil {
		return nil, err
	}
	defer tools.Close()
	out := make([]WorkspaceCheckpoint, 0, len(checkpoints))
	for _, cp := range checkpoints {
		out = append(out, WorkspaceCheckpoint{ID: cp.ID, Path: cp.Path, Status: cp.Status})
	}
	return out, nil
}

// WriteWorkspaceDiff streams the display-safe, agent-only diff from journaled
// checkpoints, not the live working tree or index.
func WriteWorkspaceDiff(ctx context.Context, req WorkspaceRequest, w io.Writer) error {
	_, tools, checkpoints, err := inspectWorkspace(req, true)
	if err != nil {
		return err
	}
	defer tools.Close()
	return session.WriteWorkspaceDiff(ctx, w, checkpoints)
}

type UndoWorkspaceRequest struct {
	Workspace, CheckpointID string
	OpenAIKey               string // Used by the broker for redaction, not authentication.
}

// UndoWorkspaceCheckpoint restores a checkpoint under its owning session's
// journal lock. The broker enforces the mutation lease, freshness and recovery.
func UndoWorkspaceCheckpoint(ctx context.Context, req UndoWorkspaceRequest) error {
	id, err := session.CheckpointOwner(req.CheckpointID)
	if err != nil {
		return err
	}
	workspace, info, err := exactWorkspace(req.Workspace)
	if err != nil {
		return err
	}
	log, err := session.Open(id, info)
	if err != nil {
		return err
	}
	defer log.Close()
	tools, err := broker.OpenForSession(workspace, "", log.Header, req.OpenAIKey)
	if err != nil {
		return err
	}
	defer tools.Close()
	return tools.Undo(ctx, log, req.CheckpointID)
}

func exactWorkspace(path string) (string, os.FileInfo, error) {
	if path == "" {
		// Standalone commands use the exact directory, not the nearest Git root.
		path = "."
	}
	workspace, err := canonicalWorkspace(path)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return "", nil, errors.New("could not identify the workspace directory")
	}
	return workspace, info, nil
}

func inspectWorkspace(req WorkspaceRequest, requireSession bool) (workspace string, tools *broker.Workspace, checkpoints []session.Checkpoint, err error) {
	if requireSession && req.SessionID == "" {
		return "", nil, nil, errors.New("provide a valid session ID")
	}
	workspace, info, err := exactWorkspace(req.Workspace)
	if err != nil {
		return "", nil, nil, err
	}
	if req.SessionID == "" {
		tools, err = broker.Open(workspace, "", req.OpenAIKey)
	} else {
		var header session.Header
		header, checkpoints, err = session.InspectWorkspace(req.SessionID, info)
		if err == nil {
			tools, err = broker.OpenForSession(workspace, "", header, req.OpenAIKey)
		}
	}
	return workspace, tools, checkpoints, err
}
