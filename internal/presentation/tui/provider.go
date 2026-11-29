package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	core "thrasymedes/internal/usecase/session"
)

type providerFinished struct {
	opening bool
	err     error
}

type providerView struct {
	textView
	summary, detail string
	account, route  string
	input           textinput.Model
	pin             core.PinnedModelRoute
	save            func(context.Context) error
}

func (m *model) providerIdle() bool {
	return !m.active && !m.stopping && !m.closing && m.pending == nil && m.accountAction == nil && m.cancelSetup == nil
}

func (m *model) browseProvider() tea.Cmd {
	if !m.providerIdle() {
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
		"Local readiness only; remote access and tool compatibility not verified.",
		"New sessions require per-edit approval (no inherited auto-write).",
		"Route: chatgpt, openai, or endpoint:NAME. Enter then type Model ID.",
		"Use configured credentials; do not enter secrets.",
	}, "\n"), account: active, input: textinput.New()}
	v.title = "Provider route"
	v.viewport = viewport.New(80, 22)
	v.input.CharLimit = 256
	v.input.EchoMode = textinput.EchoNone
	v.input.Prompt = "Route > "
	v.input.Focus()
	v.refresh()
	v.Update(tea.WindowSizeMsg{Width: max(1, m.width), Height: max(3, m.height)})
	m.secondary = v
	return nil
}

func (v *providerView) refresh() {
	v.content = v.summary + "\n" + v.detail
	if v.pin.Model == "" {
		v.content += "\n" + v.input.View()
	}
	v.textView.Update(tea.WindowSizeMsg{Width: max(1, v.viewport.Width), Height: max(3, v.viewport.Height+2)})
}

func (v *providerView) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok && key.Type != tea.KeyPgUp && key.Type != tea.KeyPgDown {
		if v.pin.Model != "" {
			return nil
		}
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(msg)
		v.refresh()
		return cmd
	}
	return v.textView.Update(msg)
}

func (m *model) providerKey(v *providerView, key tea.KeyMsg) tea.Cmd {
	if !m.providerIdle() {
		return nil
	}
	switch key.Type {
	case tea.KeyEnter:
		value := strings.TrimSpace(v.input.Value())
		if value == "" || v.pin.Model != "" {
			return nil
		}
		v.input.Reset()
		if v.route == "" {
			if value != "openai" && value != "chatgpt" && !(strings.HasPrefix(value, "endpoint:") && len(value) > len("endpoint:")) {
				v.detail = "Invalid route; choose chatgpt, openai, or endpoint:NAME."
			} else {
				v.route = value
				v.detail = ""
				v.input.Prompt = "Model ID > "
			}
			v.refresh()
			return nil
		}
		m.reviewProvider(v, value)
	case tea.KeyF3:
		if v.save == nil {
			return nil
		}
		save := v.save
		v.save = nil
		v.detail = "Saving default route…"
		v.refresh()
		m.runSetup(func(ctx context.Context) tea.Msg { return providerFinished{err: save(ctx)} })
	case tea.KeyF4:
		if v.pin.Model == "" {
			return nil
		}
		pin, cfg := v.pin, m.providerConfig
		cfg.Workspace = m.session.WorkspacePath()
		v.detail = "Opening new session…"
		v.refresh()
		m.runSetup(func(ctx context.Context) tea.Msg {
			candidate, err := completedRouteOpener(pin)(ctx, cfg, pin)
			m.setupCandidate = candidate
			return providerFinished{opening: true, err: err}
		})
	default:
		return v.Update(key)
	}
	return nil
}

func (m *model) reviewProvider(v *providerView, model string) {
	// providerConfig contains environment/dependencies, not invocation flags or grants.
	cfg := m.providerConfig
	cfg.Workspace = m.session.WorkspacePath()
	draft := cfg
	draft.Model, draft.ExplicitModel = model, true
	endpoint, custom := strings.CutPrefix(v.route, "endpoint:")
	if custom {
		draft.Endpoint = endpoint
	} else {
		draft.Provider = v.route
	}
	assessment, err := core.AssessStartup(m.ctx, draft)
	if err == nil && !assessment.Ready {
		v.detail = "Provider selection refused: " + safeText(assessment.Reason)
	} else if err != nil {
		v.detail = "Provider selection refused: " + safeText(err.Error())
	} else if v.route == "chatgpt" && assessment.Route.Account != v.account {
		v.detail = "Provider selection refused: active ChatGPT account changed; reopen /provider and choose explicitly."
	} else {
		v.pin = assessment.Route
		switch v.pin.Provider {
		case core.CustomKind:
			choice, inspectErr := core.CustomSetupAccount(cfg, endpoint)
			err = inspectErr
			if err == nil {
				v.save, err = core.ReviewCustomSetup(cfg, v.pin, choice.CredentialRef)
			}
		case "chatgpt":
			v.save, err = core.ReviewChatGPTSetup(m.ctx, cfg, v.pin)
		default:
			v.save, err = core.ReviewAPISetup(m.ctx, cfg, v.pin)
		}
		v.detail = "Selected: " + safeText(strings.Join([]string{v.pin.Provider, v.pin.Endpoint, v.pin.Account, v.pin.Model}, " · ")) + "\n"
		if err != nil {
			v.detail += "Save as default unavailable: " + safeText(err.Error()) + "\n"
		} else {
			v.detail += "F3: Save as default · "
		}
		v.detail += "F4: Open new session"
	}
	v.refresh()
}

func (m *model) finishProvider(result providerFinished) tea.Cmd {
	m.cancelSetup()
	m.cancelSetup = nil
	m.work.Wait()
	if m.closing {
		return tea.Quit
	}
	m.secondary = nil
	if result.err != nil {
		failed := "Default not confirmed; current session unchanged: "
		if result.opening {
			failed = "Provider selection refused; current session unchanged: "
		}
		m.screen.Append(failed + safeText(result.err.Error()))
		return m.bridge.next
	}
	if !result.opening {
		m.screen.Append("Default saved; current session unchanged.")
		return m.bridge.next
	}
	m.session.Close()
	m.session, m.setupCandidate = m.setupCandidate, nil
	m.screen = NewScreen("idle · Ctrl-D exit · /help commands")
	m.screen, _ = m.screen.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	m.presentSession("New session: ", "Selected route pinned to this NEW session; waiting for a fresh instruction.", nil)
	return m.bridge.next
}
