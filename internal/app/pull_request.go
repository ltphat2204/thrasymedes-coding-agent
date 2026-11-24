package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"thrasymedes/internal/domain"
	"thrasymedes/internal/infrastructure/session"
)

const PullRequestGate = "github-pr"

type PullRequest = domain.PullRequest
type PullRequestRefs = domain.PullRequestRefs
type PinnedPullRequest = domain.PinnedPullRequest

// PullRequestGitHub provides read-only observation of published refs.
type PullRequestGitHub interface {
	Resolve(context.Context, PullRequest) (PullRequestRefs, error)
}

func inspectPullRequestSession(workspace, id string) ([]session.Gate, error) {
	workspace, err := canonicalWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return nil, err
	}
	header, gates, err := session.InspectGates(id, info)
	if err != nil {
		return nil, err
	}
	if err := checkWorkspace(header, workspace, info); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".git")); !header.GitBacked || err != nil {
		return nil, errors.New("GitHub PR preparation requires a Git-backed workspace")
	}
	return gates, nil
}

func PreparePullRequest(ctx context.Context, workspace, sessionID string, pr PullRequest, gh PullRequestGitHub) (PinnedPullRequest, error) {
	if sessionID == "" || !pr.Valid() {
		return PinnedPullRequest{}, errors.New("provide a session, github.com/owner/repo, distinct branch names, and a valid title and body")
	}
	if _, err := inspectPullRequestSession(workspace, sessionID); err != nil {
		return PinnedPullRequest{}, err
	}
	refs, err := gh.Resolve(ctx, pr)
	if err != nil || !refs.Valid() {
		return PinnedPullRequest{}, errors.New("could not confirm the GitHub repository and published branches")
	}
	return PinnedPullRequest{PullRequest: pr, PullRequestRefs: refs}, nil
}

// LegacyPullRequest reads a retired proposal without consulting GitHub.
func LegacyPullRequest(workspace, gateID, fingerprint string) (PinnedPullRequest, error) {
	id, _, ok := strings.Cut(gateID, ":")
	if !ok || id == "" {
		return PinnedPullRequest{}, errors.New("provide a legacy PR gate ID")
	}
	gates, err := inspectPullRequestSession(workspace, id)
	if err != nil {
		return PinnedPullRequest{}, err
	}
	var gate session.Gate
	for _, candidate := range gates {
		if candidate.ID == gateID {
			gate = candidate
			break
		}
	}
	if gate.Kind != PullRequestGate || gate.Fingerprint != fingerprint {
		return PinnedPullRequest{}, errors.New("legacy proposal fingerprint does not match")
	}
	if gate.Status == session.GateUnknown || gate.Status == session.GateFinished {
		return PinnedPullRequest{}, errors.New("check GitHub for an existing PR before considering a new one")
	}
	var draft PinnedPullRequest
	if json.Unmarshal(gate.Action, &draft) != nil || !draft.PullRequest.Valid() || !draft.PullRequestRefs.Valid() {
		return PinnedPullRequest{}, errors.New("invalid legacy proposal")
	}
	return draft, nil
}
