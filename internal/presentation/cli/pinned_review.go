package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func reviewCommand(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, dependencies core.Dependencies) int {
	invalid := func() int { fmt.Fprintln(stderr, usage); return 2 }
	if len(args) == 0 {
		return invalid()
	}
	var report app.ReviewReport
	var id string
	var err error
	switch args[0] {
	case "run":
		flags := flag.NewFlagSet("review run", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		req := app.ReviewRequest{Dependencies: dependencies}
		flags.StringVar(&req.Spec, "spec", "", "workspace-relative spec or ticket")
		flags.Func("standards", "workspace-relative project standards (repeatable)", func(path string) error {
			req.Standards = append(req.Standards, path)
			return nil
		})
		flags.StringVar(&req.Provider, "provider", "", "model provider")
		flags.StringVar(&req.Endpoint, "endpoint", "", "named custom endpoint")
		flags.StringVar(&req.Model, "model", "gpt-4.1-mini", "review model")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 1 || req.Spec == "" || (req.Provider != "" && req.Endpoint != "") {
			return invalid()
		}
		if len(req.Standards) == 0 {
			req.Standards = []string{"AGENTS.md"}
		}
		req.SourceSession, req.Transport = flags.Arg(0), transport
		req.OpenAIKey = os.Getenv("OPENAI_API_KEY")
		req.CodeExecutable, _ = os.Executable()
		id, report, err = app.Review(ctx, req)
	case "show":
		if len(args) != 2 {
			return invalid()
		}
		report, err = app.ShowReview(args[1], dependencies)
	default:
		return invalid()
	}
	if err == nil {
		err = json.NewEncoder(stdout).Encode(report)
	}
	if err != nil {
		if id != "" {
			fmt.Fprintln(stderr, "Review session:", id)
		}
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	return 0
}
