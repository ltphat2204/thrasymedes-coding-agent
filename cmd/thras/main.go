package main

import (
	"context"
	"crypto/sha256"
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
	switch args[0] {
	case "run", "chat", "resume":
		return run(ctx, args[0], args[1:], stdout, stderr, transport)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}

const usage = `Usage: thras run [OPTIONS] 'question'
       thras chat [OPTIONS]
       thras resume [OPTIONS] [SESSION_ID]
Options: --model MODEL, --output text|json|jsonl, --non-interactive`

const maxPrompt = 32768

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

func run(ctx context.Context, command string, args []string, stdout, stderr io.Writer, transport http.RoundTripper) (exit int) {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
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
	var prompt, sessionID string
	switch command {
	case "run":
		prompt = strings.Join(flags.Args(), " ")
		if strings.TrimSpace(prompt) == "" || len(prompt) > maxPrompt {
			fmt.Fprintln(stderr, "provide a non-empty question of at most 32768 bytes")
			return 2
		}
	case "chat", "resume":
		if flags.NArg() > 1 || (command == "chat" && flags.NArg() != 0) {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		sessionID = flags.Arg(0)
	}

	output := presentation{format: *format, stdout: stdout, stderr: stderr}
	if command != "run" && *format == "json" {
		if _, err := io.WriteString(stdout, "[\n"); err != nil {
			return 1
		}
		defer func() {
			if _, err := io.WriteString(stdout, "]\n"); err != nil {
				fmt.Fprintln(stderr, "could not write CLI output")
				exit = 1
			}
		}()
		output.stdout = &jsonTurns{Writer: stdout}
	}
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
	identity, err := tools.Identity()
	if err != nil {
		return failSetup("could not identify the workspace directory")
	}
	st := identity.Sys().(*syscall.Stat_t)
	header := session.Header{Workspace: workspace, Device: uint64(st.Dev), Inode: uint64(st.Ino),
		Provider: "openai", Model: *model, CheckDigest: tools.CheckDigest(),
		CredentialFingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte("thras/openai/credential/v1\x00"+key)))}
	var log *session.Log
	if command == "resume" {
		log, err = session.Open(sessionID, identity)
	} else {
		log, err = session.Create(header, identity)
	}
	if err != nil {
		return failSetup(err.Error())
	}
	defer log.Close()
	if command == "resume" {
		saved := log.Header
		if header.Workspace != saved.Workspace || header.Device != saved.Device || header.Inode != saved.Inode {
			return failSetup("session workspace differs; resume from the original workspace directory")
		}
		if saved.CredentialFingerprint != header.CredentialFingerprint {
			return failSetup("session OpenAI credential differs or is unbound; use the original credential or start a new session")
		}
		explicitModel := false
		flags.Visit(func(f *flag.Flag) { explicitModel = explicitModel || f.Name == "model" })
		if saved.Provider != header.Provider || !modelID.MatchString(saved.Model) || strings.Contains(saved.Model, key) ||
			(explicitModel && header.Model != saved.Model) {
			return failSetup("session model route differs; omit --model or use the original model")
		}
		if header.CheckDigest != saved.CheckDigest {
			return failSetup("session project check differs; set THRAS_PROJECT_CHECK to the original argv or leave it unset if originally disabled")
		}
		*model = saved.Model
	}

	openai := provider.NewOpenAI(*model, key, transport)
	var approve agent.Approve
	if !*nonInteractive {
		approve = terminalApproval(os.Stdin, stderr)
	}
	turn := func(history []agent.Message, prompt string) int {
		return runTurn(ctx, log, output, openai, tools, approve, header.Workspace, *model,
			history, strings.ReplaceAll(prompt, key, "[REDACTED]"))
	}
	if command == "run" {
		return turn(nil, prompt)
	}
	return conversation(ctx, log, os.Stdin, stderr, failSetup, func() int {
		if err := output.idle(log.ID); err != nil {
			fmt.Fprintln(stderr, "could not write CLI output")
			return 1
		}
		return 0
	}, turn)
}

func runTurn(ctx context.Context, log *session.Log, output presentation, model agent.Provider, tools agent.Broker,
	approve agent.Approve, workspace, modelName string, history []agent.Message, prompt string) int {
	taskID := log.NextTaskID()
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
	_, err := emit("task.started", "", struct {
		Workspace string `json:"workspace"`
		Provider  string `json:"provider"`
		Model     string `json:"model"`
	}{workspace, "openai", modelName})
	var outcome agent.Outcome
	if err != nil {
		outcome = agent.Outcome{Status: "failed", Error: err.Error()}
	} else {
		outcome = agent.Turn(ctx, model, tools, approve, history, prompt, taskID, emit)
	}
	finished, err := log.Record(taskID, "task.finished", taskID, outcome)
	if err != nil {
		outcome.Status, outcome.Error = "failed", err.Error()
		finished = session.Event{Version: 1, SessionID: log.ID, TaskID: taskID, Type: "task.finished"}
	}
	if err := output.finish(&finished, outcome); err != nil {
		fmt.Fprintln(output.stderr, "could not write CLI output")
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
