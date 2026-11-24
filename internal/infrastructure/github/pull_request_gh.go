package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"thrasymedes/internal/domain"
	"time"
)

// GHAdapter uses the operator's GitHub.com authentication only to read refs.
type GHAdapter struct{}

const resolvePRQuery = `query($owner: String!, $repo: String!, $base: String!, $head: String!) {
  repository(owner: $owner, name: $repo) {
    id nameWithOwner
    base: ref(qualifiedName: $base) { name target { __typename oid } }
    head: ref(qualifiedName: $head) { name target { __typename oid } }
  }
}`

func (GHAdapter) Resolve(ctx context.Context, pr domain.PullRequest) (domain.PullRequestRefs, error) {
	if !pr.Valid() {
		return domain.PullRequestRefs{}, errors.New("invalid PR request")
	}
	name := strings.TrimPrefix(pr.Repository, "github.com/")
	owner, repo, _ := strings.Cut(name, "/")
	type ref struct {
		Name   string
		Target struct {
			Type string `json:"__typename"`
			OID  string
		}
	}
	var response struct {
		Data struct {
			Repository struct {
				ID, NameWithOwner string
				Base, Head        ref
			}
		}
		Errors []json.RawMessage
	}
	body, err := json.Marshal(map[string]any{"query": resolvePRQuery, "variables": map[string]string{
		"owner": owner, "repo": repo, "base": "refs/heads/" + pr.Base, "head": "refs/heads/" + pr.Head,
	}})
	if err != nil {
		return domain.PullRequestRefs{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "api", "graphql", "--hostname", "github.com", "--method", "POST", "--input", "-")
	cmd.Dir = "/"
	cmd.Env = append(cmd.Environ(), "GH_HOST=github.com", "GH_REPO=", "GH_PROMPT_DISABLED=1", "GH_DEBUG=", "GH_PAGER=")
	cmd.Stdin = bytes.NewReader(body)
	out, err := cmd.Output()
	if err != nil || json.Unmarshal(out, &response) != nil || len(response.Errors) != 0 {
		return domain.PullRequestRefs{}, errors.New("could not read GitHub refs through gh")
	}
	r := response.Data.Repository
	refs := domain.PullRequestRefs{RepositoryID: r.ID, BaseCommit: r.Base.Target.OID, HeadCommit: r.Head.Target.OID}
	if !strings.EqualFold(r.NameWithOwner, name) || r.Base.Name != pr.Base || r.Head.Name != pr.Head ||
		r.Base.Target.Type != "Commit" || r.Head.Target.Type != "Commit" || !refs.Valid() {
		return domain.PullRequestRefs{}, errors.New("could not confirm the requested repository and branches through gh")
	}
	return refs, nil
}
