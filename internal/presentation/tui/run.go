package tui

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"thrasymedes/internal/domain/modelroute"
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
	emptyRouteFlag := false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "model":
			cfg.ExplicitModel = true
			fallthrough
		case "provider", "endpoint":
			emptyRouteFlag = emptyRouteFlag || strings.TrimSpace(f.Value.String()) == ""
		case "resume":
			cfg.Resume = true
		}
	})
	if emptyRouteFlag || (cfg.Resume && cfg.SessionID == "") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(out.Fd())) {
		fmt.Fprintln(stderr, "thras tui requires a TTY on stdin and stdout; use the line-oriented CLI: thras chat or thras run --output jsonl")
		return 2
	}
	var s *core.Session
	var setup core.StartupAssessment
	var err error
	if cfg.Resume {
		s, err = core.Open(ctx, cfg)
	} else {
		setup, err = core.AssessStartup(ctx, cfg)
		if err == nil && setup.Ready {
			s, err = core.OpenAssessedStartup(ctx, cfg, setup.Route)
		}
	}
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
	if s == nil {
		m.setup = newSetupView(setup.Reason, func(route, model string) (core.StartupAssessment, error) {
			draft := core.Config{Dependencies: deps, OpenAIKey: cfg.OpenAIKey, Model: model, ExplicitModel: true}
			if endpoint, custom := strings.CutPrefix(route, "endpoint:"); custom {
				draft.Endpoint = endpoint
			} else {
				draft.Provider = route
			}
			return core.AssessStartup(ctx, draft)
		})
		m.setup.activePlanAccount = m.activePlanAccount
		m.setup.review = func(pin core.PinnedModelRoute) (func(context.Context) error, error) {
			if pin.Provider == "chatgpt" {
				return core.ReviewChatGPTSetup(ctx, cfg, pin)
			}
			return core.ReviewAPISetup(ctx, cfg, pin)
		}
		m.setup.custom = customSetup{
			endpoints: func() []string { return core.CustomSetupEndpoints(cfg) },
			inspect: func(endpoint string) (modelroute.CustomSetupChoice, error) {
				return core.CustomSetupAccount(cfg, endpoint)
			},
			review: func(pin core.PinnedModelRoute, credentialRef string) (func(context.Context) error, error) {
				return core.ReviewCustomSetup(cfg, pin, credentialRef)
			},
		}
		m.setup.refresh()
		m.setupConfig = core.Config{Dependencies: deps, Transport: transport, OpenAIKey: cfg.OpenAIKey,
			ProjectCheck: cfg.ProjectCheck, WorkflowMode: cfg.WorkflowMode, WorkspaceMode: cfg.WorkspaceMode, Workspace: cfg.Workspace}
	} else {
		if err := m.configureSession(cfg); err != nil {
			m.session.Close()
			fmt.Fprintln(stderr, safeText(err.Error()))
			return 1
		}
	}
	m.terminalSize = func() (int, int, error) { return term.GetSize(int(out.Fd())) }
	p := tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(stdout), tea.WithAltScreen(), tea.WithoutSignalHandler())
	_, err = p.Run()
	m.cancelTurn()
	m.cancelAccount()
	if m.cancelSetup != nil {
		m.cancelSetup()
	}
	// On terminal I/O failure there may no longer be a UI consumer. Release
	// bridge producers, then join the worker before closing shared resources.
	closeUI()
	m.work.Wait()
	if m.setupCandidate != nil {
		m.setupCandidate.Close()
	}
	if m.session != nil {
		m.session.Close()
	}
	if err != nil {
		fmt.Fprintln(stderr, safeText(err.Error()))
		return 1
	}
	return 0
}

func (m *model) configureSession(cfg core.Config) error {
	unknown, err := m.session.UnknownOutcomes()
	if err != nil {
		return err
	}
	if cfg.AutoWrite {
		m.screen.Append("Session auto-write: direct main-agent edits only. All other gates unchanged.")
	}
	// A later open is a fresh invocation, not a copy of the old route,
	// resume identity or editing grants.
	m.providerConfig = core.Config{Dependencies: cfg.Dependencies, Transport: cfg.Transport,
		OpenAIKey: cfg.OpenAIKey, ProjectCheck: cfg.ProjectCheck, WorkflowMode: cfg.WorkflowMode}
	deps, transport, ctx := cfg.Dependencies, cfg.Transport, m.ctx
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
	notice := ""
	if cfg.Resume {
		notice = "Resumed locally; waiting for a fresh instruction. No action will be replayed."
	}
	m.presentSession("Session: ", notice, unknown)
	return nil
}
