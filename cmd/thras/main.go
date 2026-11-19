package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/broker"
	"thrasymedes/internal/provider"
	"thrasymedes/internal/session"
)

func main() {
	os.Exit(entrypoint(os.Args[1:], os.Stdout, os.Stderr, nil))
}

func entrypoint(args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if args[0] != "run" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	return run(ctx, args[1:], stdout, stderr, transport)
}

const usage = "Usage: thras run [--model MODEL] [--output text|json|jsonl] [--non-interactive] 'question'"

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	// flag errors may contain supplied values. Print only the fixed usage.
	flags.SetOutput(io.Discard)
	format := flags.String("output", "text", "output format")
	model := flags.String("model", "gpt-4.1-mini", "OpenAI Responses model ID")
	nonInteractive := flags.Bool("non-interactive", false, "refuse tools that require approval")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if *format != "text" && *format != "json" && *format != "jsonl" {
		fmt.Fprintln(stderr, "--output must be text, json, or jsonl")
		return 2
	}
	prompt := strings.Join(flags.Args(), " ")
	if strings.TrimSpace(prompt) == "" || len(prompt) > 32768 {
		fmt.Fprintln(stderr, "provide a non-empty question of at most 32768 bytes")
		return 2
	}

	output := presentation{format: *format, stdout: stdout, stderr: stderr}
	failSetup := func(message string) int {
		_ = output.finish(nil, agent.Outcome{Status: "failed", Error: message})
		return 1
	}
	key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	if key == "" {
		return failSetup("set OPENAI_API_KEY to use the OpenAI Responses provider")
	}
	if !modelID.MatchString(*model) || strings.Contains(*model, key) {
		return failSetup("invalid OpenAI model ID; specify a supported Responses model with --model")
	}
	workspace, err := os.Getwd()
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil || strings.Contains(workspace, key) {
		return failSetup("could not determine the workspace directory")
	}
	tools, err := broker.Open(workspace, key, os.Getenv("THRAS_PROJECT_CHECK"))
	if err != nil {
		return failSetup(err.Error())
	}
	defer tools.Close()
	log, err := session.Create()
	if err != nil {
		return failSetup(err.Error())
	}
	defer log.Close()

	taskID := log.ID + ":1"
	emit := func(kind, parent string, data any) (string, error) {
		event, err := log.Record(taskID, kind, parent, data)
		if err != nil {
			return "", err
		}
		if err := output.emit(event, data); err != nil {
			return "", fmt.Errorf("could not write CLI output")
		}
		return event.ID, nil
	}
	_, err = emit("task.started", "", struct {
		Workspace string `json:"workspace"`
		Provider  string `json:"provider"`
		Model     string `json:"model"`
	}{workspace, "openai", *model})
	var outcome agent.Outcome
	if err != nil {
		outcome = agent.Outcome{Status: "failed", Error: err.Error()}
	} else {
		prompt = strings.ReplaceAll(prompt, key, "[REDACTED]")
		openai := provider.NewOpenAI(*model, key, transport)
		var approve agent.Approve
		if !*nonInteractive {
			approve = terminalApproval(os.Stdin, stderr)
		}
		outcome = agent.Turn(ctx, openai, tools, approve, nil, prompt, taskID, emit)
	}
	finished, err := log.Record(taskID, "task.finished", taskID, outcome)
	if err != nil {
		outcome.Status, outcome.Error = "failed", err.Error()
	}
	if err := output.finish(&finished, outcome); err != nil {
		fmt.Fprintln(stderr, "could not write CLI output")
		return 1
	}
	switch outcome.Status {
	case "completed":
		return 0
	case "stopped":
		return 130
	case "approval_required":
		return 3
	default:
		return 1
	}
}
