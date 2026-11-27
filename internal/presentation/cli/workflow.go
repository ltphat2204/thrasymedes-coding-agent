package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func workflowCommand(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, dependencies core.Dependencies) int {
	if len(args) > 0 && (args[0] == "run" || args[0] == "resume") {
		return ticketWorkflowCommand(ctx, args, stdout, stderr, transport, dependencies)
	}
	const help = "Usage: thras workflow explain [--session ID] [--task TASK_ID]"
	if len(args) == 0 || args[0] != "explain" {
		fmt.Fprintln(stderr, help)
		return 2
	}
	flags := flag.NewFlagSet("workflow explain", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	id := flags.String("session", "", "inspect a specific session")
	task := flags.String("task", "", "inspect a specific task")
	if err := flags.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(stdout, help)
		return 0
	} else if err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, help)
		return 2
	}
	report, err := app.ExplainWorkflow("", *id, *task, dependencies)
	if err == nil {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(report)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
