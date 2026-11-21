package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	"thrasymedes/internal/session"
)

const prUsage = `Usage: thras pr propose --session ID --repo github.com/OWNER/REPO --base BRANCH --head PUBLISHED_BRANCH --title TITLE [--body BODY]
       thras gate show GATE_ID
       thras gate approve GATE_ID github-pr FINGERPRINT
       thras pr create GATE_ID FINGERPRINT

PR creation only uses already-published branches. It never pushes. GitHub does
not offer an atomic expected-head check for PR creation; if the returned refs
differ from the approved refs, inspect GitHub before taking further action.`

func pullRequestCommand(ctx context.Context, args []string, stdout, stderr io.Writer, gh app.PullRequestGitHub) int {
	invalid := func() int { fmt.Fprintln(stderr, prUsage); return 2 }
	if len(args) == 0 {
		return invalid()
	}
	var gate session.Gate
	var err error
	switch args[0] {
	case "-h", "--help":
		fmt.Fprintln(stdout, prUsage)
		return 0
	case "propose":
		flags := flag.NewFlagSet("pr propose", flag.ContinueOnError)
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
		gate, err = app.ProposePullRequest(ctx, ".", id, pr, gh)
	case "create":
		if len(args) != 3 {
			return invalid()
		}
		gate, err = app.CreatePullRequest(ctx, ".", args[1], args[2], gh)
	default:
		return invalid()
	}
	if err == nil {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(gate)
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	if gate.Status == session.GatePending {
		return 3
	}
	return 0
}
