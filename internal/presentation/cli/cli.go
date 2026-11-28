package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"thrasymedes/internal/app"
	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/delegation"
	"thrasymedes/internal/usecase/resources"
	core "thrasymedes/internal/usecase/session"
)

// RunOptions carries independently composed application capabilities.
type RunOptions struct {
	Session    core.Dependencies
	Providers  app.ProviderManagement
	Delegation delegation.Dependencies
	Resources  resources.Dependencies
	Inspection core.InspectionDependencies
	Workspace  app.WorkspaceDependencies
	LSP        app.LSPDependencies
	MCP        app.MCPDependencies
}

// Run parses commands and renders application results. Its caller owns signals and process exit.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, _ app.Browser, github app.PullRequestGitHub, adapters ...RunOptions) int {
	var options RunOptions
	if len(adapters) > 0 {
		options = adapters[0]
	}
	dependencies := options.Session
	providers := options.Providers
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	switch args[0] {
	case "delegate":
		if len(args) != 3 || args[1] != "status" {
			fmt.Fprintln(stderr, "Usage: thras delegate status SESSION_ID")
			return 2
		}
		report, err := app.DelegationStatus(args[2], options.Delegation)
		if err == nil {
			err = json.NewEncoder(stdout).Encode(report)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	case "workflow":
		return workflowCommand(ctx, args[1:], stdout, stderr, transport, dependencies)
	case "push":
		return pushCommand(ctx, args[1:], stdout, stderr, dependencies)
	case "resources", "prefs":
		return guidanceCommand(args[0], args[1:], stdout, stderr, options.Resources)
	case "memory":
		return memoryCommand(args[1:], stdout, stderr, options.Resources)
	case "mcp":
		return runMCP(ctx, args[1:], stdout, stderr, options.MCP)
	case "handoff":
		return handoffCommand(args[1:], stdout, stderr, dependencies, options.Inspection)
	case "compact":
		return compactSession(ctx, args[1:], stdout, stderr, transport, dependencies)
	case "gate":
		return gateCommand(args[1:], stdout, stderr, dependencies)
	case "pr":
		return pullRequestCommand(ctx, args[1:], stdout, stderr, github, dependencies)
	case "trace":
		if len(args) != 3 || args[1] != "show" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		trace, err := app.InspectCodeTrace(options.Inspection, args[2])
		if err == nil {
			encoder := json.NewEncoder(stdout)
			encoder.SetIndent("", "  ")
			err = encoder.Encode(trace)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	case "accounts":
		if len(args) < 3 || args[2] != "openai" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if args[1] == "list" && len(args) == 3 {
			ids, active, err := providers.ListChatGPTRegistrations()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			for _, id := range ids {
				if id == active {
					fmt.Fprintln(stdout, id, "(active)")
				} else {
					fmt.Fprintln(stdout, id)
				}
			}
			return 0
		}
		if args[1] == "use" && len(args) == 5 && args[3] == "--account" && providers.ValidChatGPTAccountID(args[4]) {
			if err := providers.SelectChatGPTRegistration(args[4]); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			fmt.Fprintln(stdout, "Active ChatGPT account:", args[4])
			return 0
		}
		if args[1] != "login" && args[1] != "logout" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if args[1] == "logout" {
			if len(args) != 3 {
				fmt.Fprintln(stderr, usage)
				return 2
			}
			result, err := providers.LogoutChatGPT(ctx)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			switch {
			case !result.HadConnection:
				fmt.Fprintln(stdout, "No active ChatGPT connection.")
			case result.RevocationConfirmed:
				fmt.Fprintln(stdout, "Signed out of ChatGPT locally; remote revocation confirmed.")
			default:
				fmt.Fprintln(stderr, "Signed out of ChatGPT locally; remote revocation was not confirmed. To disconnect the app, open ChatGPT Settings.")
			}
			return 0
		}
		var options app.ChatGPTLoginOptions
		switch {
		case len(args) == 3:
		case len(args) == 4 && args[3] == "--new":
			options.NewRegistration = true
		case len(args) == 5 && args[3] == "--account" && providers.ValidChatGPTAccountID(args[4]):
			options.AccountID = args[4]
		default:
			fmt.Fprintln(stderr, usage)
			return 2
		}
		fmt.Fprintln(stderr, chatGPTNotice)
		account, err := providers.LoginChatGPT(ctx, options)
		if account != "" {
			fmt.Fprintln(stdout, "ChatGPT account ID:", account)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if options.NewRegistration {
			fmt.Fprintln(stdout, "ChatGPT registration saved. Activate it explicitly with: thras accounts use openai --account", account)
		} else {
			fmt.Fprintln(stdout, "ChatGPT connection authorized. Using ChatGPT plan. Manage usage:", app.ChatGPTUsageURL)
		}
		return 0
	case "models":
		if len(args) > 1 && args[1] == "probe" {
			return probeModel(ctx, args[2:], stdout, stderr, providers)
		}
		return listModels(ctx, args[1:], stdout, stderr, providers)
	case "context":
		return explainContext(args[1:], stdout, stderr, dependencies, options.Inspection)
	case "project", "git", "diff", "checkpoint", "undo", "lsp":
		return workspaceCommand(ctx, args[0], args[1:], stdout, stderr, options.Workspace, options.LSP)
	case "commit":
		return commitCommand(ctx, args[1:], stdout, stderr, dependencies)
	case "review":
		return reviewCommand(ctx, args[1:], stdout, stderr, transport, dependencies)
	case "run", "chat", "resume":
		return run(ctx, args[0], args[1:], stdout, stderr, transport, dependencies)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
}

const chatGPTNotice = "Continue with ChatGPT: Thrasymedes stores your verified account identity and tokens locally to use your ChatGPT plan for inference. Selected prompts, conversation history and broker tool results are sent to OpenAI. Manage usage: https://chatgpt.com/settings/usage"

const usage = `Usage: thras run [OPTIONS] [--delegate] 'question'
       thras chat [OPTIONS]
       thras tui [--provider PROVIDER | --endpoint ENDPOINT] [--model MODEL] [--workflow auto|direct] [--workspace direct|worktree]
       thras resume [OPTIONS] [SESSION_ID]
       thras delegate status SESSION_ID
       thras resources explain | resources skill NAME [REFERENCE]
       thras prefs explain [--session ID] | prefs edit user|project FILE
       thras workflow explain [--session ID] [--task TASK_ID]
       thras workflow run [--provider PROVIDER | --endpoint ENDPOINT] [--model MODEL] [--non-interactive] MANIFEST
       thras workflow resume [--correct] [--non-interactive] RUN_ID
       thras push propose SESSION BRANCH COMMIT_SESSION...
       thras push status ID | thras push execute ID FINGERPRINT
       thras memory add|update|inspect|review|forget|recall ...
       thras mcp list | mcp load NAME (--stdio COMMAND [ARGS...] | --http URL) | mcp revoke NAME
       thras context --explain SESSION_ID
       thras compact SESSION_ID
       thras gate show ID | thras gate approve|reject ID ACTION FINGERPRINT
       thras pr --help
       thras trace show TRACE_ID
       thras project [--session ID]
       thras git status [--session ID]
       thras diff --session ID
       thras review run --spec FILE [--standards FILE ...] [--model MODEL] SESSION_ID
       thras review show REVIEW_SESSION_ID
       thras commit propose [--workspace PATH] --session ID --review REVIEW_ID --message MESSAGE
       thras commit status [--workspace PATH] --session ID
       thras commit approve|reject [--workspace PATH] --session ID --fingerprint FINGERPRINT
       thras checkpoint list --session ID
       thras undo --checkpoint ID
       thras lsp --enable-lsp [--session ID] OPERATION [ARGUMENTS]
       thras handoff save --decisions TEXT --next TEXT [--check RUN_ID ...] SESSION_ID
       thras handoff show HANDOFF_ID
       thras run --handoff HANDOFF_ID [OPTIONS] 'question'
       thras accounts login openai [--new | --account ACCOUNT_ID]
       thras accounts list openai
       thras accounts use openai --account ACCOUNT_ID
       thras accounts logout openai
       thras models list --provider chatgpt | --endpoint ENDPOINT
       thras models probe (--provider chatgpt | --endpoint ENDPOINT) --model MODEL
Options: --provider openai|chatgpt, --endpoint ENDPOINT, --model MODEL_OR_ROUTE, --output text|json|jsonl, --non-interactive, --auto-write (fresh run/chat only), --workspace direct|worktree (run/chat), --workflow auto|direct, --model-rounds 7 (direct run without delegation), --enable-lsp, --skill NAME, --docs-host HOST (repeatable), --pref-task KIND, --pref-language LANGUAGE, --pref-path PATH, --pref-task-file FILE`

const maxPrompt = 32768

func run(ctx context.Context, command string, args []string, stdout, stderr io.Writer, transport http.RoundTripper, dependencies core.Dependencies) (exit int) {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	// flag errors may contain supplied values. Print only the fixed usage.
	flags.SetOutput(io.Discard)
	format := flags.String("output", "text", "output format")
	model := flags.String("model", "gpt-4.1-mini", "OpenAI Responses model ID")
	providerName := flags.String("provider", "", "model provider")
	endpoint := flags.String("endpoint", "", "named custom endpoint")
	workflowMode := flags.String("workflow", "auto", "select phases automatically or skip optional phases")
	autoWrite := flags.Bool("auto-write", false, "authorize direct main-agent file edits for a fresh session only")
	var workspaceMode string
	if command != "resume" {
		flags.StringVar(&workspaceMode, "workspace", "", "direct (default) or worktree workspace")
	}
	var docsHosts []string
	flags.Func("docs-host", "allow fetching documentation from an exact HTTPS hostname", func(host string) error {
		docsHosts = append(docsHosts, host)
		return nil
	})
	skill := flags.String("skill", "", "select one workspace skill by name")
	prefTask := flags.String("pref-task", "", "task kind for preference resolution")
	prefLanguage := flags.String("pref-language", "", "language for preference resolution")
	prefPath := flags.String("pref-path", "", "workspace-relative path for preference resolution")
	prefTaskFile := flags.String("pref-task-file", "", "explicit task preference file")
	enableLSP := flags.Bool("enable-lsp", false, "trust and use the installed TypeScript language server")
	var handoffID string
	var delegate bool
	var modelRounds string
	if command == "run" {
		flags.StringVar(&modelRounds, "model-rounds", "", "opt into seven responses for a direct coding run")
		flags.BoolVar(&delegate, "delegate", false, "enable bounded foreground coding delegation")
		flags.StringVar(&handoffID, "handoff", "", "start a fresh session from a saved handoff")
	}
	nonInteractive := flags.Bool("non-interactive", false, "refuse tools that require approval")
	revisePlan := flags.String("revise-plan", "", "revise a rejected, stale, or expired plan with feedback")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if *workflowMode != "auto" && *workflowMode != "direct" {
		fmt.Fprintln(stderr, "--workflow must be auto or direct")
		return 2
	}
	explicitModel, explicitHandoff, explicitWorkspace, explicitRounds := false, false, false, false
	flags.Visit(func(f *flag.Flag) {
		explicitRounds = explicitRounds || f.Name == "model-rounds"
		explicitModel = explicitModel || f.Name == "model"
		explicitHandoff = explicitHandoff || f.Name == "handoff"
		explicitWorkspace = explicitWorkspace || f.Name == "workspace"
	})
	var modelResponseLimit int
	if explicitRounds {
		if modelRounds != "7" || *workflowMode != "direct" || delegate {
			fmt.Fprintln(stderr, "--model-rounds accepts only 7 and requires --workflow direct without --delegate")
			return 2
		}
		modelResponseLimit = 7
	}
	if explicitWorkspace && workspaceMode != app.WorkspaceDirect && workspaceMode != app.WorkspaceWorktree {
		fmt.Fprintln(stderr, "--workspace must be direct or worktree")
		return 2
	}
	if explicitHandoff && handoffID == "" {
		fmt.Fprintln(stderr, "provide a handoff ID with --handoff")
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

	if *revisePlan != "" && (command != "resume" || sessionID == "") {
		fmt.Fprintln(stderr, "--revise-plan requires resume and a session ID")
		return 2
	}
	if *endpoint != "" && *providerName != "" {
		fmt.Fprintln(stderr, "choose either --provider or --endpoint")
		return 2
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
	var apiKey string
	if *providerName == "" || *providerName == "openai" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}
	s, err := app.Open(ctx, app.Config{Dependencies: dependencies,
		AutoWrite: *autoWrite, Delegate: delegate, HandoffID: handoffID, WorkspaceMode: workspaceMode, WorkflowMode: *workflowMode, ModelResponseLimit: modelResponseLimit, DocsHosts: docsHosts, Skill: *skill,
		PreferenceTask: *prefTask, PreferenceLanguage: *prefLanguage, PreferencePath: *prefPath, TaskPreferenceFile: *prefTaskFile,
		Provider: *providerName, Endpoint: *endpoint, Model: *model, ExplicitModel: explicitModel, OpenAIKey: apiKey,
		ProjectCheck: os.Getenv("THRAS_PROJECT_CHECK"), Resume: command == "resume", SessionID: sessionID, Transport: transport,
	})
	if err != nil {
		return output.fail("setup", "", err.Error())
	}
	defer s.Close()
	if *autoWrite {
		fmt.Fprintln(stderr, "Edit mode:", s.EditMode(), "(direct main-agent file edits only; other gates unchanged)")
	}
	if s.WorkspaceMode() == app.WorkspaceWorktree {
		fmt.Fprintf(stderr, "Managed worktree: %s\n", terminalText(s.WorkspacePath()))
	}
	if s.GitBacked() {
		fmt.Fprintln(stderr, "Git approval boundary: model-requested project checks, language servers, and MCP calls are unavailable; verify independently outside the managed task.")
	}
	if *enableLSP {
		if err := s.EnableLSP(); err != nil {
			fmt.Fprintf(stderr, "LSP unavailable: %s. Ordinary tools remain available.\n", err)
		} else {
			fmt.Fprintln(stderr, lspTrustNotice)
		}
	}
	for _, name := range s.SkippedNPMChecks() {
		fmt.Fprintf(stderr, "npm check %q was skipped: its definition cannot be safely previewed.\n", name)
	}
	executable, codeErr := os.Executable()
	if codeErr == nil {
		codeErr = s.VerifyCodeMode(ctx, executable)
	}
	if codeErr != nil {
		fmt.Fprintln(stderr, "Code Mode unavailable; direct tools remain available:", terminalText(codeErr.Error()))
	}
	if endpoint, account, model, ok := s.CustomModelRoute(); ok {
		fmt.Fprintln(stderr, "Using custom endpoint:", endpoint, "· account:", account, "· model:", model, "· quota: unknown")
	}
	if name, endpoint, model := s.Route(); name == "chatgpt" {
		output.chatGPTPlan = true
		fmt.Fprintln(stderr, "Using ChatGPT plan.", endpoint, "model:", model, "· Manage usage:", app.ChatGPTUsageURL)
	}
	var approve agent.Approve
	if !*nonInteractive {
		approve = terminalApproval(os.Stdin, stderr)
	}
	if command == "resume" {
		if *revisePlan != "" {
			gate, err := s.RevisePlan(ctx, *revisePlan)
			if err != nil {
				return output.fail("planning", s.ID(), err.Error())
			}
			return output.alignment(gate)
		}
		route, err := s.ResumeRoute()
		if err != nil {
			phase := "persistence"
			if errors.Is(err, app.ErrInvalidPlanningDraft) {
				phase = "planning"
			}
			return output.fail(phase, s.ID(), err.Error())
		}
		switch route.Action {
		case app.ResumePlannedWorkflow:
			return resumePlannedTickets(ctx, s, route.Gate, output, *nonInteractive, apiKey, transport, dependencies)
		case app.ResumeAlignedTurn:
			finished, outcome, err := s.ResumeAlignment(ctx, route.Gate, approve, output.emit)
			return finishTurn(s, output, finished, outcome, err)
		case app.ResumeWaiting:
			return output.alignment(route.Gate)
		}
	}
	turn := func(prompt string) int { return runTurn(ctx, s, output, approve, prompt) }
	if command == "run" {
		return turn(prompt)
	}
	return conversation(ctx, s, os.Stdin, output, turn)
}

func runTurn(ctx context.Context, s *app.Session, output presentation, approve agent.Approve, prompt string) int {
	finished, outcome, err := s.Turn(ctx, prompt, approve, output.emit)
	return finishTurn(s, output, finished, outcome, err)
}

func finishTurn(s *app.Session, output presentation, finished app.TurnEvent, outcome agent.Outcome, err error) int {
	var waiting *app.AlignmentWait
	if errors.As(err, &waiting) {
		return output.alignment(waiting.Gate)
	}
	if err != nil {
		return output.fail("persistence", s.ID(), err.Error())
	}
	if err := output.finish(finished, outcome); err != nil {
		fmt.Fprintln(output.stderr, "could not write CLI output")
		return 1
	}
	if outcome.Status == "completed" {
		return 0
	}
	return failedTurnExit(outcome.Status)
}

func failedTurnExit(status string) int {
	switch status {
	case "stopped":
		return 130
	case "approval_required":
		return 3
	default:
		return 1
	}
}
