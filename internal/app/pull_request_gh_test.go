package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	pr := PullRequest{Repository: "github.com/example/repo", Base: "main", Head: "topic/ready", Title: "Exact title", Body: "First\nSecond"}
	gh := GHAdapter{}
	t.Setenv("PR_TEST_RESPONSE", `{"data":{"repository":{"id":"repo-id","nameWithOwner":"example/repo","base":{"name":"main","target":{"__typename":"Commit","oid":"`+base+`"}},"head":{"name":"topic/ready","target":{"__typename":"Commit","oid":"`+head+`"}}}}}`)
	refs, err := gh.Resolve(context.Background(), pr)
	if err != nil || refs != (PullRequestRefs{"repo-id", base, head}) {
		t.Fatalf("could not confirm fixture refs: %+v (%v)", refs, err)
	}
	if vars := readRequest(resolvePRQuery); string(vars["head"]) != `"refs/heads/topic/ready"` || string(vars["base"]) != `"refs/heads/main"` {
		t.Fatalf("query didn't resolve fully qualified branches: %s", vars)
	}
	response := `{"data":{"createPullRequest":{"pullRequest":{"number":42,"repository":{"id":"repo-id"},"baseRefName":"main","baseRefOid":"` + base + `","headRefName":"topic/ready","headRefOid":"` + head + `"}}}}`
	t.Setenv("PR_TEST_RESPONSE", response)
	pinned := PinnedPullRequest{pr, refs}
	if n, err := gh.Create(context.Background(), pinned); n != 42 || err != nil {
		t.Fatalf("fixture creation not confirmed: %d (%v)", n, err)
	}
	var input map[string]string
	if err := json.Unmarshal(readRequest(createPRMutation)["input"], &input); err != nil || len(input) != 5 ||
		input["repositoryId"] != refs.RepositoryID || input["title"] != pr.Title || input["body"] != pr.Body ||
		input["baseRefName"] != pr.Base || input["headRefName"] != pr.Head {
		t.Fatalf("wrong mutation input: %v (%v)", input, err)
	}
	t.Setenv("PR_TEST_RESPONSE", strings.Replace(response, head, base, 1))
	if _, err := gh.Create(context.Background(), pinned); err == nil {
		t.Fatal("mutation with mismatched returned head was reported as successful")
	}
}
