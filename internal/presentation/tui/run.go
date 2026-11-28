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

	core "thrasymedes/internal/usecase/session"
)

const usage = "Usage: thras tui [--provider openai|chatgpt | --endpoint ENDPOINT] [--model MODEL] [--workflow auto|direct] [--workspace direct|worktree]"

// Run owns presentation lifetime; shared Open/Turn/Close remain the only agent
// lifecycle. In particular Close must not race an active Turn.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, deps core.Dependencies) int {
	flags := flag.NewFlagSet("tui", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	cfg := core.Config{Dependencies: deps, Transport: transport, OpenAIKey: os.Getenv("OPENAI_API_KEY"), ProjectCheck: os.Getenv("THRAS_PROJECT_CHECK")}
	flags.StringVar(&cfg.Provider, "provider", "", "provider")
	flags.StringVar(&cfg.Endpoint, "endpoint", "", "endpoint")
	flags.StringVar(&cfg.Model, "model", "gpt-4.1-mini", "model")
	flags.StringVar(&cfg.WorkflowMode, "workflow", "auto", "workflow")
	flags.StringVar(&cfg.WorkspaceMode, "workspace", "", "workspace mode")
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
	})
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
	defer s.Close()
	// This independent lifetime lets the UI drain durable outcomes after turn
	// cancellation, including when the process signal context is already done.
	lifetime, closeUI := context.WithCancel(context.Background())
	defer closeUI()
	m := newModel(ctx, lifetime, s)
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
