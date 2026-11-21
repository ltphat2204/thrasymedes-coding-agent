package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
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

// PullRequestGitHub is a trusted, human-command-only adapter. Resolve must
// read current server state (not tracking refs); Create must never publish refs.
type PullRequestGitHub interface {
	Resolve(context.Context, PullRequest) (PullRequestRefs, error)
	Create(context.Context, PinnedPullRequest) (int, error)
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

func openPullRequestLog(workspace, id string) (*session.Log, error) {
	workspace, err := canonicalWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return nil, err
	}
	log, err := session.Open(id, info)
	if err != nil {
		return nil, err
	}
	if err = checkWorkspace(log.Header, workspace, info); err == nil {
		if _, statErr := os.Lstat(filepath.Join(workspace, ".git")); statErr != nil {
			err = errors.New("GitHub PR approvals require a Git-backed workspace")
		}
	}
	if err != nil {
		log.Close()
		return nil, err
	}
	return log, nil
}

func ProposePullRequest(ctx context.Context, workspace, sessionID string, pr PullRequest, gh PullRequestGitHub) (session.Gate, error) {
	if sessionID == "" || !pr.valid() {
		return session.Gate{}, errors.New("provide a session, github.com/owner/repo, distinct branch names, and a valid title and body")
	}
	log, err := openPullRequestLog(workspace, sessionID)
	if err != nil {
		return session.Gate{}, err
	}
	defer log.Close()
	refs, err := gh.Resolve(ctx, pr)
	if err != nil || !refs.valid() {
		return session.Gate{}, errors.New("could not confirm the GitHub repository and published branches; no PR was attempted")
	}
	return log.RequestGate(log.NextTaskID(), PullRequestGate, PinnedPullRequest{pr, refs}, time.Now().Add(time.Hour))
}

func CreatePullRequest(ctx context.Context, workspace, gateID, fingerprint string, gh PullRequestGitHub) (session.Gate, error) {
	id, _, ok := strings.Cut(gateID, ":")
	if !ok || id == "" {
		return session.Gate{}, errors.New("provide a PR gate ID")
	}
	log, err := openPullRequestLog(workspace, id)
	if err != nil {
		return session.Gate{}, err
	}
	defer log.Close()
	gate, err := log.Gate(gateID)
	if err != nil {
		return session.Gate{}, err
	}
	if gate.Kind != PullRequestGate || gate.Fingerprint != fingerprint {
		return session.Gate{}, errors.New("PR approval action or fingerprint does not match")
	}
	if gate.Status == session.GatePending {
		return gate, nil
	}
	if gate.Status == session.GateUnknown {
		return session.Gate{}, errors.New("PR creation outcome UNKNOWN; inspect GitHub before taking further action; will not retry")
	}
	if gate.Status != session.GateApproved {
		return session.Gate{}, errors.New("PR approval gate is " + string(gate.Status))
	}
	var pinned PinnedPullRequest
	if json.Unmarshal(gate.Action, &pinned) != nil || !pinned.PullRequest.valid() || !pinned.PullRequestRefs.valid() {
		return session.Gate{}, errors.New("invalid pinned PR action")
	}
	refs, err := gh.Resolve(ctx, pinned.PullRequest)
	if err != nil {
		return session.Gate{}, errors.New("could not revalidate the GitHub target; no PR was attempted")
	}
	if refs != pinned.PullRequestRefs {
		// Permanently invalidate a drifted proposal, even if the refs move back.
		finish, err := log.StartGate(gateID, PullRequestGate, fingerprint)
		if err != nil {
			return session.Gate{}, err
		}
		if err := finish(struct {
			Status string `json:"status"`
		}{"stale"}); err != nil {
			return session.Gate{}, err
		}
		return session.Gate{}, errors.New("GitHub target drifted; no PR was attempted; create a new proposal")
	}
	if err := ctx.Err(); err != nil {
		return session.Gate{}, err
	}
	finish, err := log.StartGate(gateID, PullRequestGate, fingerprint)
	if err != nil {
		return session.Gate{}, err
	}
	number, err := gh.Create(ctx, pinned)
	if err != nil || number <= 0 {
		return session.Gate{}, errors.New("PR creation outcome UNKNOWN; inspect GitHub before taking further action; will not retry")
	}
	if err := finish(struct {
		URL string `json:"url"`
	}{URL: "https://" + pinned.Repository + "/pull/" + strconv.Itoa(number)}); err != nil {
		return session.Gate{}, errors.New("PR created but could not record the outcome; inspect GitHub before taking further action; will not retry")
	}
	return log.Gate(gateID)
}
