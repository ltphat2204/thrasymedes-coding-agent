package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"

	"thrasymedes/internal/app"
	"thrasymedes/internal/provider"
)

func probeModel(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("models probe", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("provider", "", "provider")
	model := flags.String("model", "", "model ID")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *name != "chatgpt" || *model == "" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	fmt.Fprintln(stderr, "Using ChatGPT plan for a tool capability probe. Manage usage:", provider.ChatGPTUsageURL)
	if err := app.ProbeChatGPTTools(ctx, *model, transport); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "Tool calling verified on the selected ChatGPT model; no tool was executed."); err != nil {
		fmt.Fprintln(stderr, "could not write probe result")
		return 1
	}
	return 0
}
