package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// GHAdapter trusts the gh binary on the operator's PATH and its GitHub.com
// authentication. It never runs git or invokes gh's interactive PR flow.
type GHAdapter struct{}

const resolvePRQuery = `query($owner: String!, $repo: String!, $base: String!, $head: String!) {
  repository(owner: $owner, name: $repo) {
    id nameWithOwner
    base: ref(qualifiedName: $base) { name target { __typename oid } }
    head: ref(qualifiedName: $head) { name target { __typename oid } }
  }
}`

const createPRMutation = `mutation($input: CreatePullRequestInput!) {
  createPullRequest(input: $input) {
    pullRequest { number repository { id } baseRefName baseRefOid headRefName headRefOid }
  }
}`

func (GHAdapter) Resolve(ctx context.Context, pr PullRequest) (PullRequestRefs, error) {
	if !pr.valid() {
		return PullRequestRefs{}, errors.New("invalid PR request")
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
	var data struct {
		Repository struct {
			ID, NameWithOwner string
			Base, Head        ref
		}
	}
	err := ghGraphQL(ctx, resolvePRQuery, map[string]any{
		"owner": owner, "repo": repo, "base": "refs/heads/" + pr.Base, "head": "refs/heads/" + pr.Head,
	}, &data)
	r := data.Repository
	refs := PullRequestRefs{r.ID, r.Base.Target.OID, r.Head.Target.OID}
	if err != nil || !strings.EqualFold(r.NameWithOwner, name) || r.Base.Name != pr.Base || r.Head.Name != pr.Head ||
		r.Base.Target.Type != "Commit" || r.Head.Target.Type != "Commit" || !refs.valid() {
		return PullRequestRefs{}, errors.New("could not confirm the requested repository and branches through gh")
	}
	return refs, nil
}

func (GHAdapter) Create(ctx context.Context, pr PinnedPullRequest) (int, error) {
	if !pr.PullRequest.valid() || !pr.PullRequestRefs.valid() {
		return 0, errors.New("invalid pinned PR request")
	}
	var data struct {
		CreatePullRequest struct {
			PullRequest struct {
				Number                                           int
				Repository                                       struct{ ID string }
				BaseRefName, BaseRefOID, HeadRefName, HeadRefOID string
			}
		}
	}
	// GitHub takes branch names, not an expected-head precondition. Revalidation
	// happens immediately before the mutation; also check for a concurrent ref
	// change in the response, which must not be treated as a confirmed success.
	err := ghGraphQL(ctx, createPRMutation, map[string]any{"input": map[string]string{
		"repositoryId": pr.RepositoryID, "baseRefName": pr.Base, "headRefName": pr.Head,
		"title": pr.Title, "body": pr.Body,
	}}, &data)
	r := data.CreatePullRequest.PullRequest
	if err != nil || r.Number <= 0 || r.Repository.ID != pr.RepositoryID || r.BaseRefName != pr.Base ||
		r.HeadRefName != pr.Head || r.BaseRefOID != pr.BaseCommit || r.HeadRefOID != pr.HeadCommit {
		return 0, errors.New("gh did not confirm creation against the approved refs")
	}
	return r.Number, nil
}

func ghGraphQL(ctx context.Context, query string, vars map[string]any, data any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "api", "graphql", "--hostname", "github.com", "--method", "POST", "--input", "-")
	cmd.Dir = "/" // Do not consult the workspace's Git configuration.
	cmd.Env = append(cmd.Environ(), "GH_HOST=github.com", "GH_REPO=", "GH_PROMPT_DISABLED=1", "GH_DEBUG=", "GH_PAGER=")
	cmd.Stdin = bytes.NewReader(body)
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	var response struct {
		Data   json.RawMessage
		Errors []json.RawMessage
	}
	if json.Unmarshal(out, &response) != nil || len(response.Errors) != 0 || len(response.Data) == 0 {
		return errors.New("invalid or unsuccessful gh response")
	}
	return json.Unmarshal(response.Data, data)
}
