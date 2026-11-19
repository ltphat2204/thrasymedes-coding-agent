package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"

	"thrasymedes/internal/app"
)

func probeModel(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("models probe", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("provider", "", "provider")
	model := flags.String("model", "", "model ID")
	endpoint := flags.String("endpoint", "", "custom endpoint")
	if flags.Parse(args) != nil || flags.NArg() != 0 || !modelTarget(*name, *endpoint) || *model == "" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	var err error
	target := "custom model"
	if *endpoint != "" {
		fmt.Fprintln(stderr, "The tool capability probe makes one inference request to the selected custom endpoint.")
		err = app.ProbeCustomTools(ctx, *endpoint, *model, transport)
	} else {
		target = "ChatGPT model"
		fmt.Fprintln(stderr, "Using ChatGPT plan for a tool capability probe. Manage usage:", app.ChatGPTUsageURL)
		err = app.ProbeChatGPTTools(ctx, *model, transport)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "Tool calling verified on the selected %s; no tool was executed.\n", target); err != nil {
		fmt.Fprintln(stderr, "could not write probe result")
		return 1
	}
	return 0
}
