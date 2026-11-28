package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

const PullRequestGate = core.PullRequestGate

type PullRequest = core.PullRequest
type PullRequestRefs = core.PullRequestRefs
type PinnedPullRequest = core.PinnedPullRequest
type PullRequestGitHub = core.PullRequestGitHub

func PreparePullRequest(ctx context.Context, workspace, id string, pr PullRequest, gh PullRequestGitHub, deps core.Dependencies) (PinnedPullRequest, error) {
	return core.PreparePullRequest(ctx, workspace, id, pr, gh, deps)
}
func LegacyPullRequest(workspace, gateID, fingerprint string, deps core.Dependencies) (PinnedPullRequest, error) {
	return core.LegacyPullRequest(workspace, gateID, fingerprint, deps)
}
