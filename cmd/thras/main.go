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
	"thrasymedes/internal/presentation/tui"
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

// applicationDependencies is manual composition. Git adapters supply I/O;
// proposal execution and workflow gate policy are owned by the use cases.
func applicationDependencies() core.Dependencies {
	return sessionruntime.Dependencies()
}

func entrypointWithBrowser(args []string, stdout, stderr io.Writer, transport http.RoundTripper, browser app.Browser) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dependencies := applicationDependencies()
	resources := resourceadapter.Dependencies()
	dependencies.Guidance, dependencies.Memory, dependencies.CheckTimeout = resources.Sources, resources.Memory, resources.CheckTimeout
	if len(args) == 0 || args[0] == "tui" {
		if len(args) != 0 {
			args = args[1:]
		}
		return tui.Run(ctx, args, stdout, stderr, transport, dependencies, tui.Options{Management: provider.Management(transport, browser, dependencies)})
	}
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
