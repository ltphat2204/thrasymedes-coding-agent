package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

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

func (pr PullRequest) Valid() bool {
	return githubRepository.MatchString(pr.Repository) && !strings.HasSuffix(pr.Repository, "/.") && !strings.HasSuffix(pr.Repository, "/..") &&
		validPRBranch(pr.Base) && validPRBranch(pr.Head) && pr.Base != pr.Head &&
		strings.TrimSpace(pr.Title) != "" && !strings.ContainsAny(pr.Title, "\r\n\x00") && !strings.ContainsRune(pr.Body, 0) &&
		utf8.ValidString(pr.Title) && utf8.ValidString(pr.Body) && len(pr.Title)+len(pr.Body) <= 64<<10
}

func (refs PullRequestRefs) Valid() bool {
	return refs.RepositoryID != "" && githubCommit.MatchString(refs.HeadCommit) && githubCommit.MatchString(refs.BaseCommit)
}
