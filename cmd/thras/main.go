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
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/resourceadapter"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/presentation/cli"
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

func entrypointWithBrowser(args []string, stdout, stderr io.Writer, transport http.RoundTripper, browser app.Browser) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dependencies := sessionruntime.Dependencies()
	resources := resourceadapter.Dependencies()
	dependencies.Guidance, dependencies.Memory, dependencies.CheckTimeout = resources.Sources, resources.Memory, resources.CheckTimeout
	return cli.Run(ctx, args, stdout, stderr, transport, browser, github.GHAdapter{}, cli.RunOptions{
		Session: dependencies, Resources: resources,
		Providers:  provider.Management(transport, browser, dependencies),
		Delegation: sessionruntime.DelegationDependencies(),
		Inspection: sessionruntime.InspectionDependencies(),
	})
}
