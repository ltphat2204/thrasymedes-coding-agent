package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/codemode"
	"thrasymedes/internal/infrastructure/desktop"
	"thrasymedes/internal/infrastructure/github"
	"thrasymedes/internal/infrastructure/mcpadapter"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/resourceadapter"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/presentation/cli"
	core "thrasymedes/internal/usecase/session"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "codemode-worker" {
		if codemode.Worker(os.Args[2:]) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(entrypoint(os.Args[1:], os.Stdout, os.Stderr, nil))
}

func entrypoint(args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	return entrypointWithBrowser(args, stdout, stderr, transport, desktop.OpenBrowser)
}

// applicationDependencies is manual composition, including explicit transitions
// for review/commit until tickets 05/06 migrate those policies inward.
func applicationDependencies() core.Dependencies {
	deps := sessionruntime.Dependencies()
	deps.Workflow.OpenSession = func(ctx context.Context, cfg core.Config) (*core.Session, error) {
		s, err := app.Open(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return s.Session, nil
	}
	deps.Workflow.Review = app.Review
	deps.Workflow.ShowReview = app.ShowWorkspaceReview
	deps.Workflow.CommitProposal = app.CommitProposal
	deps.Workflow.CheckTicketCheckout = app.CheckTicketCheckout
	deps.Workflow.VerifyTicketCommit = app.VerifyTicketCommit
	return deps
}

func entrypointWithBrowser(args []string, stdout, stderr io.Writer, transport http.RoundTripper, browser app.Browser) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dependencies := applicationDependencies()
	resources := resourceadapter.Dependencies()
	dependencies.Guidance, dependencies.Memory, dependencies.CheckTimeout = resources.Sources, resources.Memory, resources.CheckTimeout
	return cli.Run(ctx, args, stdout, stderr, transport, browser, github.GHAdapter{}, cli.RunOptions{
		Session: dependencies, Resources: resources,
		Providers:  provider.Management(transport, browser, dependencies),
		Delegation: sessionruntime.DelegationDependencies(),
		Inspection: sessionruntime.InspectionDependencies(),
		Workspace:  sessionruntime.WorkspaceDependencies(),
		LSP:        sessionruntime.LSPDependencies(),
		MCP:        mcpadapter.Dependencies(),
	})
}
