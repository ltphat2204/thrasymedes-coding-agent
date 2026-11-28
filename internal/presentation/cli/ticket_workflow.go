package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"thrasymedes/internal/app"
	"thrasymedes/internal/domain/textsafe"
	core "thrasymedes/internal/usecase/session"
)

func ticketWorkflowCommand(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, dependencies core.Dependencies) int {
	flags := flag.NewFlagSet("workflow "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var start app.StartTicketWorkflowRequest
	var resume app.ResumeTicketWorkflowRequest
	starting := args[0] == "run"
	if starting {
		flags.StringVar(&start.Provider, "provider", "", "model provider")
		flags.StringVar(&start.Endpoint, "endpoint", "", "named custom endpoint")
		flags.StringVar(&start.Model, "model", "gpt-4.1-mini", "model")
	} else {
		flags.BoolVar(&resume.Correct, "correct", false, "correct a rejected ticket before asking for fresh QA")
	}
	nonInteractive := flags.Bool("non-interactive", false, "refuse tools that require approval")
	if err := flags.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(stdout, usage)
		return 0
	} else if err != nil || flags.NArg() != 1 || flags.Arg(0) == "" || (start.Provider != "" && start.Endpoint != "") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	flags.Visit(func(f *flag.Flag) { start.ExplicitModel = start.ExplicitModel || f.Name == "model" })
	key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	output := presentation{format: "text", stdout: stdout, stderr: stderr}
	opts := ticketWorkflowOptions(output, *nonInteractive, key, transport, dependencies)
	var result app.TicketWorkflowResult
	var err error
	if starting {
		start.ManifestPath = flags.Arg(0)
		result, err = app.StartTicketWorkflow(ctx, start, opts)
	} else {
		resume.RunID = flags.Arg(0)
		result, err = app.ResumeTicketWorkflow(ctx, resume, opts)
	}
	return renderTicketWorkflow(output, key, result, err)
}

func ticketWorkflowOptions(output presentation, nonInteractive bool, key string, transport http.RoundTripper, dependencies core.Dependencies) app.TicketWorkflowOptions {
	executable, _ := os.Executable()
	opts := app.TicketWorkflowOptions{Dependencies: dependencies,
		OpenAIKey: key, ProjectCheck: os.Getenv("THRAS_PROJECT_CHECK"), CodeExecutable: executable,
		Transport: transport, ObserveTurn: output.emit,
	}
	if !nonInteractive {
		opts.Approve = terminalApproval(os.Stdin, output.stderr)
	}
	opts.ObserveWorkflow = func(event app.TicketWorkflowEvent) error {
		switch event.Stage {
		case app.TicketWorkflowStarted:
			if _, err := fmt.Fprintln(output.stdout, "Workflow run:", event.RunID); err != nil {
				return errors.New("could not report workflow run ID")
			}
		case app.TicketAccepted:
			fmt.Fprintln(output.stdout, "Accepted ticket:", event.TicketID)
		case app.TicketImplementing:
			fmt.Fprintln(output.stdout, "Implementing ticket:", event.TicketID, "· session:", event.SessionID)
		case app.TicketTurnFinished:
			if err := output.finish(event.Turn.Event, event.Turn.Outcome); err != nil {
				return errors.New("could not write CLI output")
			}
		}
		return nil
	}
	return opts
}

func renderTicketWorkflow(output presentation, key string, result app.TicketWorkflowResult, err error) int {
	if err != nil {
		fmt.Fprintln(output.stderr, terminalText(textsafe.Redact(err.Error(), key)))
		return 1
	}
	if result.Gate != nil {
		switch result.WaitReason {
		case app.TicketQARejected:
			fmt.Fprintln(output.stderr, "Work retained. Resume with --correct to attempt correction and request fresh QA.")
		case app.TicketCommitApproved:
			fmt.Fprintln(output.stderr, "Approval recorded; use the separate commit command to execute it.")
		}
		return output.alignment(*result.Gate)
	}
	if result.Completed {
		fmt.Fprintln(output.stdout, "COMPLETED")
		return 0
	}
	if result.Turn != nil {
		return failedTurnExit(result.Turn.Outcome.Status)
	}
	return 1
}
