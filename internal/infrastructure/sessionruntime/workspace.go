package sessionruntime

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/projectintel"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
	workspacecase "thrasymedes/internal/usecase/workspace"
)

// WorkspaceDependencies reuses the same identity, journal and broker adapters as
// sessions and planning, exposing only standalone workspace capabilities.
func WorkspaceDependencies() workspacecase.Dependencies {
	runtime := Dependencies()
	return workspacecase.Dependencies{
		ExactWorkspace: runtime.CanonicalExactWorkspace,
		Identify:       runtime.InspectWorkspace,
		InspectCheckpoints: func(id string, selected core.WorkspaceIdentity) (values.Header, []values.Checkpoint, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, nil, err
			}
			return session.InspectWorkspace(id, info)
		},
		OpenJournal: func(id string, selected core.WorkspaceIdentity) (workspacecase.UndoJournal, error) {
			j, err := runtime.OpenJournal(id, selected)
			if err != nil {
				return nil, err
			}
			return j.(*Journal), nil
		},
		OpenWorkspace: func(path string, header *values.Header, secrets ...string) (workspacecase.Workspace, error) {
			w, err := runtime.OpenWorkspace(path, "", header, secrets...)
			if err != nil {
				return nil, err
			}
			return w.(*Workspace), nil
		},
		Discover: projectintel.Discover,
		// Ticket 05 retains the agent-only diff/display implementation.
		WriteDiff: session.WriteWorkspaceDiff,
	}
}
