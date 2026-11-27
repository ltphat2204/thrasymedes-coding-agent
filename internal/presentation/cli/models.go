package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
)

func modelTarget(name, endpoint string) bool {
	return (name == "chatgpt" && endpoint == "") || (name == "" && endpoint != "")
}

func listModels(ctx context.Context, args []string, stdout, stderr io.Writer, providers app.ProviderManagement) int {
	flags := flag.NewFlagSet("models list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("provider", "", "provider")
	endpoint := flags.String("endpoint", "", "custom endpoint")
	if len(args) == 0 || args[0] != "list" || flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if !modelTarget(*name, *endpoint) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	models, err := providers.ListModels(ctx, *endpoint)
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
