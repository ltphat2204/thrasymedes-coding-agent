package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"

	"thrasymedes/internal/provider"
)

func listModels(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("models list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("provider", "", "provider")
	endpoint := flags.String("endpoint", "", "custom endpoint")
	if len(args) == 0 || args[0] != "list" || flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	var models []provider.ListedModel
	var err error
	switch {
	case *name == "chatgpt" && *endpoint == "":
		models, err = provider.ListChatGPTModels(ctx, transport)
	case *name == "" && *endpoint != "":
		models, err = provider.ListCustomModels(ctx, *endpoint, transport)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(models) == 0 {
		if *name == "chatgpt" {
			fmt.Fprintln(stderr, "No listable models for the active ChatGPT connection.")
		} else {
			fmt.Fprintln(stderr, "No listable models for the selected custom endpoint.")
		}
	}
	for _, model := range models {
		if model.DisplayName == "" {
			_, err = fmt.Fprintln(stdout, model.ID)
		} else {
			_, err = fmt.Fprintf(stdout, "%s\t%s\n", model.ID, model.DisplayName)
		}
		if err != nil {
			fmt.Fprintln(stderr, "could not write model catalog")
			return 1
		}
	}
	return 0
}
