package sessionruntime

import (
	"context"
	"os"
	"path/filepath"

	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	core "thrasymedes/internal/usecase/session"
)

func validObjectID(id string) bool { return ValidObjectID(id) }

// GitDependencies supplies repository/transport facts and lock lifetimes only.
func GitDependencies() core.GitDependencies {
	return core.GitDependencies{
		InspectGates: func(id string, selected core.WorkspaceIdentity) (values.Header, []core.Gate, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, nil, err
			}
			return session.InspectGates(id, info)
		},
		LockMutation: func(ctx context.Context, selected core.WorkspaceIdentity) (func(), error) {
			info, err := identityInfo(selected)
			if err != nil {
				return nil, err
			}
			return broker.LockWorkspaceMutation(ctx, selected.Path, info)
		},
		Commit: func(workspace string) core.CommitRepository { return commitGit{workspace} },
		Push: func(ctx context.Context, workspace string, header values.Header) (core.PushRepository, error) {
			return openPushRepository(ctx, workspace, header, githubPush{})
		},
		HasCheckout: func(workspace string) bool { _, err := os.Lstat(filepath.Join(workspace, ".git")); return err == nil },
	}
}

func openPushRepository(ctx context.Context, workspace string, header values.Header, remote pushTransport) (core.PushRepository, error) {
	git, err := newPushGit(ctx)
	if err != nil {
		return nil, err
	}
	admin, common := filepath.Join(workspace, ".git"), filepath.Join(workspace, ".git")
	if managed := header.ManagedWorktree; managed != nil {
		admin = managed.GitDir
		common = filepath.Dir(filepath.Dir(admin))
	}
	return &pushRepository{git, admin, common, remote}, nil
}
