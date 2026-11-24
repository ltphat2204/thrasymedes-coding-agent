package github

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"thrasymedes/internal/domain"
)

func TestGHAdapterUsesOnlyPinnedGitHubAPI(t *testing.T) {
	dir := t.TempDir()
	requestFile := filepath.Join(dir, "request")
	t.Setenv("PATH", dir) // No real gh or Git executable is reachable.
	t.Setenv("PR_TEST_REQUEST", requestFile)
	stub := `#!/bin/sh
[ "$*" = 'api graphql --hostname github.com --method POST --input -' ] || exit 1
[ "$GH_HOST" = github.com ] && [ -z "$GH_REPO" ] || exit 1
/bin/cat > "$PR_TEST_REQUEST" || exit 1
printf '%s\n' "$PR_TEST_RESPONSE"
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	readRequest := func(query string) map[string]json.RawMessage {
		t.Helper()
		data, err := os.ReadFile(requestFile)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Query     string
			Variables map[string]json.RawMessage
		}
		if err := json.Unmarshal(data, &got); err != nil || got.Query != query {
			t.Fatalf("unexpected gh input: %s (%v)", data, err)
		}
		return got.Variables
	}
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	pr := domain.PullRequest{Repository: "github.com/example/repo", Base: "main", Head: "topic/ready", Title: "Exact title", Body: "First\nSecond"}
	gh := GHAdapter{}
	t.Setenv("PR_TEST_RESPONSE", `{"data":{"repository":{"id":"repo-id","nameWithOwner":"example/repo","base":{"name":"main","target":{"__typename":"Commit","oid":"`+base+`"}},"head":{"name":"topic/ready","target":{"__typename":"Commit","oid":"`+head+`"}}}}}`)
	refs, err := gh.Resolve(context.Background(), pr)
	if err != nil || refs != (domain.PullRequestRefs{RepositoryID: "repo-id", BaseCommit: base, HeadCommit: head}) {
		t.Fatalf("could not confirm fixture refs: %+v (%v)", refs, err)
	}
	if vars := readRequest(resolvePRQuery); string(vars["head"]) != `"refs/heads/topic/ready"` || string(vars["base"]) != `"refs/heads/main"` {
		t.Fatalf("query didn't resolve fully qualified branches: %s", vars)
	}
}
