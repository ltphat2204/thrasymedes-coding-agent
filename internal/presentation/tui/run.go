package tui

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	management "thrasymedes/internal/usecase/provider"
	core "thrasymedes/internal/usecase/session"
)

const usage = "Usage: thras tui [--resume SESSION_ID] [--provider openai|chatgpt | --endpoint ENDPOINT] [--model MODEL] [--workflow auto|direct] [--workspace direct|worktree] [--auto-write (fresh sessions only)]"

// Options carries independently composed capabilities; no concrete defaults.
type Options struct {
	Management management.Management
}

// Run owns presentation lifetime; shared Open/Turn/Close remain the only agent
// lifecycle. In particular Close must not race an active Turn.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, deps core.Dependencies, options Options) int {
	flags := flag.NewFlagSet("tui", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	cfg := core.Config{Dependencies: deps, Transport: transport, OpenAIKey: os.Getenv("OPENAI_API_KEY"), ProjectCheck: os.Getenv("THRAS_PROJECT_CHECK")}
	flags.StringVar(&cfg.Provider, "provider", "", "provider")
	flags.StringVar(&cfg.Endpoint, "endpoint", "", "endpoint")
	flags.StringVar(&cfg.Model, "model", "gpt-4.1-mini", "model")
	flags.StringVar(&cfg.WorkflowMode, "workflow", "auto", "workflow")
	flags.StringVar(&cfg.WorkspaceMode, "workspace", "", "workspace mode")
	flags.StringVar(&cfg.SessionID, "resume", "", "resume a saved session by ID from its original workspace")
	flags.BoolVar(&cfg.AutoWrite, "auto-write", false, "authorize direct main-agent file edits for a fresh session only")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || (cfg.Provider != "" && cfg.Endpoint != "") {
		fmt.Fprintln(stderr, usage)
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "model" {
			cfg.ExplicitModel = true
		}
		if f.Name == "resume" {
			cfg.Resume = true
		}
	})
	if cfg.Resume && cfg.SessionID == "" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		fmt.Fprintln(stderr, "thras tui requires a TTY on stdin and stdout; use the line-oriented CLI: thras chat or thras run --output jsonl")
		return 2
	}
	s, err := core.Open(ctx, cfg)
	if err != nil {
		fmt.Fprintln(stderr, safeText(err.Error()))
		return 1
	}
	var controller *model
	defer func() {
		if controller != nil {
			controller.session.Close()
		} else {
			s.Close()
		}
	}()
	unknown, err := s.UnknownOutcomes()
	if err != nil {
		fmt.Fprintln(stderr, safeText(err.Error()))
		return 1
	}
	// This independent lifetime lets the UI drain durable outcomes after turn
	// cancellation, including when the process signal context is already done.
	lifetime, closeUI := context.WithCancel(context.Background())
	defer closeUI()
	m := newModel(ctx, lifetime, s)
	m.providers = options.Management
	m.screen.SetMode(s.EditMode())
	if cfg.AutoWrite {
		m.screen.Append("Session auto-write: direct main-agent edits only. All other gates unchanged.")
	}
	controller = m
	m.configureProvider(cfg)
	m.querySessions = func() (core.SavedSessionPage, error) {
		return core.ListSavedSessions(ctx, deps, 20)
	}
	m.openSaved = func(saved core.SavedSession) (*core.Session, error) {
		// Construct a resume invocation, not a copy of fresh-session grants or
		// route overrides. Open revalidates the saved identity and pinned route.
		return core.Open(ctx, core.Config{Dependencies: deps, Transport: transport,
			OpenAIKey: cfg.OpenAIKey, ProjectCheck: cfg.ProjectCheck, WorkflowMode: cfg.WorkflowMode,
			Resume: true, SessionID: saved.ID, Workspace: saved.Workspace})
	}
	provider, endpoint, model := s.Route()
	m.screen.Append("Route: " + safeText(provider+" · "+endpoint+" · "+model))
	m.screen.Append("Workspace: " + safeText(s.WorkspacePath()))
	if cfg.Resume {
		m.screen.Append("Resumed locally; waiting for a fresh instruction. No action will be replayed.")
	}
	for _, action := range unknown {
		text := fmt.Sprintf("Unknown tool outcome: %q (start %s) has no recorded result.", action.Name, action.ID)
		if action.Path != "" {
			text += fmt.Sprintf(" Affected path: %q.", action.Path)
		}
		m.screen.Append(safeText(text))
	}
	if len(unknown) != 0 {
		m.screen.Append("Inspect the workspace before giving a fresh instruction. No retry or rollback will run automatically.")
	}
	// Match the CLI's shared capability verification, outside the UI loop.
	executable, codeErr := os.Executable()
	if codeErr == nil {
		codeErr = s.VerifyCodeMode(ctx, executable)
	}
	if codeErr != nil {
		m.screen.Append("Code Mode unavailable; direct tools remain available: " + safeText(codeErr.Error()))
	}
	if s.GitBacked() {
		m.screen.Append("Git boundary: model-requested project checks, language servers and MCP are unavailable; verify independently.")
	}
	if s.WorkspaceMode() == "worktree" {
		m.screen.Append("Managed worktree: " + safeText(s.WorkspacePath()))
	}
	m.terminalSize = func() (int, int, error) { return term.GetSize(int(out.Fd())) }
	p := tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(stdout), tea.WithAltScreen(), tea.WithoutSignalHandler())
	_, err = p.Run()
	m.cancelTurn()
	m.cancelAccount()
	// On terminal I/O failure there may no longer be a UI consumer. Release
	// bridge producers, then join the worker before closing shared resources.
	closeUI()
	m.work.Wait()
	if err != nil {
		fmt.Fprintln(stderr, safeText(err.Error()))
		return 1
	}
	return 0
}
