package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	core "thrasymedes/internal/usecase/session"
)

type providerChosen struct {
	view         *providerView
	route, model string
}

type providerView struct {
	textView
	summary   string
	errorText string
	account   string
	input     textinput.Model
	route     string
}

func (m *model) browseProvider() tea.Cmd {
	if m.active || m.closing || m.accountAction != nil {
		m.screen.Append("/provider is available only while idle; Stop and wait for the terminal outcome before selecting a route.")
		return nil
	}
	active := "none"
	if m.providers.Accounts != nil {
		_, saved, err := m.providers.ListChatGPTRegistrations()
		if err != nil {
			m.screen.Append("Provider account query failed: " + safeText(err.Error()))
			return nil
		}
		if saved != "" {
			active = saved
		}
	}
	pinned := m.session.PinnedRoute()
	account := pinned.Account
	if account == "" {
		account = "none (not ChatGPT)"
	}
	v := &providerView{summary: strings.Join([]string{
		"Active saved ChatGPT account: " + safeText(active),
		"Pinned session account: " + safeText(account),
		"Pinned provider: " + safeText(pinned.Provider),
		"Pinned endpoint: " + safeText(pinned.Endpoint),
		"Pinned model: " + safeText(pinned.Model),
		"Local saved identity only; no live catalog, refresh or inference.",
		"Explicit choice creates a NEW session; never rewrites this session.",
		"New sessions require per-edit approval (no inherited auto-write).",
		"Route: chatgpt, openai, or endpoint:NAME. Enter then type Model ID.",
	}, "\n"), input: textinput.New()}
	v.account = active
	v.title = "Provider route"
	v.viewport = viewport.New(80, 22)
	v.input.CharLimit = 256
	v.input.Prompt = "Route > "
	v.input.Focus()
	v.refresh()
	v.Update(tea.WindowSizeMsg{Width: max(1, m.width), Height: max(3, m.height)})
	m.secondary = v
	return nil
}

func (v *providerView) refresh() {
	v.content = v.summary + "\n" + v.errorText + "\n" + v.input.View()
	v.textView.Update(tea.WindowSizeMsg{Width: max(1, v.viewport.Width), Height: max(3, v.viewport.Height+2)})
}
func (v *providerView) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok {
		if key.Type == tea.KeyEnter {
			value := strings.TrimSpace(v.input.Value())
			if value == "" {
				return nil
			}
			if v.route == "" {
				if value != "chatgpt" && value != "openai" && !(strings.HasPrefix(value, "endpoint:") && len(value) > len("endpoint:")) {
					v.errorText = "Invalid route; choose chatgpt, openai, or endpoint:NAME."
					v.refresh()
					return nil
				}
				v.route = value
				v.errorText = ""
				v.input.Reset()
				v.input.Prompt = "Model ID (Enter creates NEW session) > "
				v.refresh()
				return nil
			}
			return func() tea.Msg { return providerChosen{view: v, route: v.route, model: value} }
		}
		// Paging remains available even while editing the explicit choice.
		if key.Type != tea.KeyPgUp && key.Type != tea.KeyPgDown {
			var cmd tea.Cmd
			v.input, cmd = v.input.Update(msg)
			v.refresh()
			return cmd
		}
	}
	return v.textView.Update(msg)
}

func (m *model) configureProvider(cfg core.Config) {
	m.openProvider = func(route, model string) (*core.Session, error) {
		// Construct a fresh invocation. Do not copy Resume, SessionID, Saved, route
		// defaults or AutoWrite from the invocation that opened the old controller.
		next := core.Config{Dependencies: cfg.Dependencies, Transport: cfg.Transport,
			OpenAIKey: cfg.OpenAIKey, ProjectCheck: cfg.ProjectCheck, WorkflowMode: cfg.WorkflowMode,
			Workspace: m.session.WorkspacePath(), Model: model, ExplicitModel: true}
		if strings.HasPrefix(route, "endpoint:") {
			next.Endpoint = strings.TrimPrefix(route, "endpoint:")
		} else {
			next.Provider = route
		}
		return core.Open(m.ctx, next)
	}
}

func (m *model) selectProvider(choice providerChosen) {
	if m.active || m.closing || m.pending != nil || m.accountAction != nil || m.secondary != choice.view || m.openProvider == nil {
		return
	}
	m.work.Wait()
	if choice.route == "chatgpt" && m.providers.Accounts != nil {
		_, active, err := m.providers.ListChatGPTRegistrations()
		if err != nil || active != choice.view.account {
			m.secondary = nil
			m.screen.Append("Provider selection refused: active ChatGPT account changed or unavailable; reopen /provider and choose explicitly.")
			return
		}
	}
	candidate, err := m.openProvider(choice.route, choice.model)
	// Recheck the actual pin too: an external account selector can race Open.
	if err == nil && choice.route == "chatgpt" && candidate.PinnedRoute().Account != choice.view.account {
		candidate.Close()
		m.secondary = nil
		m.screen.Append("Provider selection refused: active ChatGPT account changed; reopen /provider and choose explicitly.")
		return
	}
	if err != nil {
		m.secondary = nil
		m.screen.Append("Provider selection refused; current session unchanged: " + safeText(err.Error()))
		return
	}
	m.session.Close()
	m.session = candidate
	m.secondary = nil
	m.screen = NewScreen("idle · Ctrl-D exit · /help commands")
	m.screen.SetMode(candidate.EditMode())
	m.screen, _ = m.screen.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	m.screen.Append("New session: " + safeText(candidate.ID()))
	pinned := candidate.PinnedRoute()
	m.screen.Append("Route: " + safeText(pinned.Provider+" · "+pinned.Endpoint+" · "+pinned.Account+" · "+pinned.Model))
	m.screen.Append("Workspace: " + safeText(candidate.WorkspacePath()))
	m.screen.Append("Selected route pinned to this NEW session; waiting for a fresh instruction.")
	executable, codeErr := os.Executable()
	if codeErr == nil {
		codeErr = candidate.VerifyCodeMode(m.ctx, executable)
	}
	if codeErr != nil {
		m.screen.Append("Code Mode unavailable; direct tools remain available: " + safeText(codeErr.Error()))
	}
	if candidate.GitBacked() {
		m.screen.Append("Git boundary: model-requested project checks, language servers and MCP are unavailable; verify independently.")
	}
}
