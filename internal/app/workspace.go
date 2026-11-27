package app

import (
	"context"
	"io"

	workspace "thrasymedes/internal/usecase/workspace"
)

type WorkspaceRequest = workspace.Request
type Project = workspace.Project
type ProjectPackage = workspace.ProjectPackage
type WorkspaceCheckpoint = workspace.Checkpoint
type UndoWorkspaceRequest = workspace.UndoRequest
type WorkspaceDependencies = workspace.Dependencies

func DiscoverProject(req WorkspaceRequest, deps WorkspaceDependencies) (Project, error) {
	return workspace.DiscoverProject(req, deps)
}

func WorkspaceGitStatus(ctx context.Context, req WorkspaceRequest, deps WorkspaceDependencies) (string, error) {
	return workspace.GitStatus(ctx, req, deps)
}

func ListWorkspaceCheckpoints(req WorkspaceRequest, deps WorkspaceDependencies) ([]WorkspaceCheckpoint, error) {
	return workspace.ListCheckpoints(req, deps)
}

// WriteWorkspaceDiff retains ticket 05's explicit agent-only diff transition.
func WriteWorkspaceDiff(ctx context.Context, req WorkspaceRequest, w io.Writer, deps WorkspaceDependencies) error {
	return workspace.WriteDiff(ctx, req, w, deps)
}

func UndoWorkspaceCheckpoint(ctx context.Context, req UndoWorkspaceRequest, deps WorkspaceDependencies) error {
	return workspace.UndoCheckpoint(ctx, req, deps)
}
