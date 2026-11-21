package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/session"
)

const PullRequestGate = "github-pr"

type PullRequest struct {
	Repository string `json:"repository"` // github.com/owner/repo
	Base       string `json:"base"`
	Head       string `json:"head"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

type PullRequestRefs struct {
	RepositoryID string `json:"repository_id"`
	BaseCommit   string `json:"base_commit"`
	HeadCommit   string `json:"head_commit"`
}

type PinnedPullRequest struct {
	PullRequest
	PullRequestRefs
}

// PullRequestGitHub provides read-only observation of published refs.
type PullRequestGitHub interface {
	Resolve(context.Context, PullRequest) (PullRequestRefs, error)
}

var (
	githubRepository = regexp.MustCompile(`^github\.com/[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)
	githubCommit     = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

func validPRBranch(ref string) bool {
	if ref == "" || ref == "@" || ref == "HEAD" || strings.HasPrefix(ref, "-") || strings.HasPrefix(ref, "refs/") ||
		strings.HasSuffix(ref, ".") || strings.Contains(ref, "..") || strings.Contains(ref, "@{") ||
		strings.ContainsAny(ref, " ~^:?*[\\") || !utf8.ValidString(ref) {
		return false
	}
	for _, r := range ref {
		if r < 32 || r == 127 {
			return false
		}
	}
	for _, part := range strings.Split(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func (pr PullRequest) valid() bool {
	return githubRepository.MatchString(pr.Repository) && !strings.HasSuffix(pr.Repository, "/.") && !strings.HasSuffix(pr.Repository, "/..") &&
		validPRBranch(pr.Base) && validPRBranch(pr.Head) && pr.Base != pr.Head &&
		strings.TrimSpace(pr.Title) != "" && !strings.ContainsAny(pr.Title, "\r\n\x00") && !strings.ContainsRune(pr.Body, 0) &&
		utf8.ValidString(pr.Title) && utf8.ValidString(pr.Body) && len(pr.Title)+len(pr.Body) <= 64<<10
}

func (refs PullRequestRefs) valid() bool {
	return refs.RepositoryID != "" && githubCommit.MatchString(refs.HeadCommit) && githubCommit.MatchString(refs.BaseCommit)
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
	if sessionID == "" || !pr.valid() {
		return PinnedPullRequest{}, errors.New("provide a session, github.com/owner/repo, distinct branch names, and a valid title and body")
	}
	if _, err := inspectPullRequestSession(workspace, sessionID); err != nil {
		return PinnedPullRequest{}, err
	}
	refs, err := gh.Resolve(ctx, pr)
	if err != nil || !refs.valid() {
		return PinnedPullRequest{}, errors.New("could not confirm the GitHub repository and published branches")
	}
	return PinnedPullRequest{pr, refs}, nil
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
	if json.Unmarshal(gate.Action, &draft) != nil || !draft.PullRequest.valid() || !draft.PullRequestRefs.valid() {
		return PinnedPullRequest{}, errors.New("invalid legacy proposal")
	}
	return draft, nil
}
