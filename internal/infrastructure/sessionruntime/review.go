package sessionruntime

import (
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// PinReviewArtifact maps the review artifact port to the existing secure,
// bounded broker filesystem reader. It neither selects evidence nor redacts it.
func (w *Workspace) PinReviewArtifact(path string) agent.ToolResult {
	return w.Workspace.PinReviewArtifact(path)
}

// ReviewDependencies supplies only inspection opening and snapshot rendering.
// Source selection, pinning, findings and reviewer lifecycle stay inward.
func ReviewDependencies() core.ReviewDependencies {
	return core.ReviewDependencies{
		OpenSource: func(id string, selected core.WorkspaceIdentity) (core.ReviewSource, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return nil, err
			}
			return session.OpenReviewSource(id, info)
		},
		RenderPatch: session.RenderPatch,
	}
}
