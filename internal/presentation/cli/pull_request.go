package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

const prUsage = `Usage: thras pr prepare --session ID --repo github.com/OWNER/REPO --base BRANCH --head PUBLISHED_BRANCH --title TITLE [--body BODY]

Verify the observed head in GitHub before opening the PR manually. Thrasymedes never opens a PR.`

func pullRequestCommand(ctx context.Context, args []string, stdout, stderr io.Writer, gh app.PullRequestGitHub, deps core.Dependencies) int {
	invalid := func() int { fmt.Fprintln(stderr, prUsage); return 2 }
	if len(args) == 0 {
		return invalid()
	}
	var draft app.PinnedPullRequest
	var err error
	legacy := args[0] == "create"
	switch args[0] {
	case "-h", "--help":
		fmt.Fprintln(stdout, prUsage)
		return 0
	case "prepare":
		flags := flag.NewFlagSet("pr prepare", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		var id string
		var pr app.PullRequest
		flags.StringVar(&id, "session", "", "owning session ID")
		flags.StringVar(&pr.Repository, "repo", "", "GitHub repository")
		flags.StringVar(&pr.Base, "base", "", "base branch")
		flags.StringVar(&pr.Head, "head", "", "published head branch")
		flags.StringVar(&pr.Title, "title", "", "PR title")
		flags.StringVar(&pr.Body, "body", "", "PR body")
		if parseErr := flags.Parse(args[1:]); errors.Is(parseErr, flag.ErrHelp) {
			fmt.Fprintln(stdout, prUsage)
			return 0
		} else if parseErr != nil || flags.NArg() != 0 || id == "" {
			return invalid()
		}
		draft, err = app.PreparePullRequest(ctx, ".", id, pr, gh, deps)
	case "create":
		fmt.Fprintln(stderr, "PR creation is manual; legacy approvals cannot authorize a GitHub write.")
		if len(args) != 3 {
			return invalid()
		}
		draft, err = app.LegacyPullRequest(".", args[1], args[2], deps)
	default:
		return invalid()
	}
	if err == nil {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(draft)
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	fmt.Fprintln(stderr, "Verify the observed head in GitHub before opening the PR manually.")
	if legacy {
		return 1
	}
	return 0
}
