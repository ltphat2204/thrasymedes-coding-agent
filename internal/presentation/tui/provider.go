package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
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
	picker          *modelPicker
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
		"Remote authentication, model access and tool compatibility not verified.",
		"New sessions require per-edit approval (no inherited auto-write).",
		"Route: chatgpt, openai, or endpoint:NAME. ChatGPT loads live models; other routes use Model ID.",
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
	if v.picker != nil && v.pin.Model == "" {
		v.content += "\nUp/Down select · Enter review · Esc Back · Ctrl-D exit · R Retry"
		v.content = ansi.Hardwrap(v.content, max(1, v.viewport.Width), true)
		list, row := v.picker.content(max(1, v.viewport.Width))
		selectedLine := strings.Count(v.content, "\n") + 1 + row
		v.content += "\n" + list
		v.viewport.SetContent(v.content)
		if selectedLine < v.viewport.YOffset {
			v.viewport.SetYOffset(selectedLine)
		}
		if selectedLine >= v.viewport.YOffset+v.viewport.Height {
			v.viewport.SetYOffset(selectedLine - v.viewport.Height + 1)
		}
		return
	}
	if v.pin.Model == "" {
		v.content += "\n" + v.input.View()
	}
	v.textView.Update(tea.WindowSizeMsg{Width: max(1, v.viewport.Width), Height: max(3, v.viewport.Height+2)})
	if v.pin.Model != "" {
		v.viewport.GotoBottom()
	}
}

func (v *providerView) Update(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		v.textView.Update(msg)
		v.refresh()
		return nil
	}
	if v.picker != nil && v.pin.Model == "" {
		return v.textView.Update(msg)
	}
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
	if key.Type == tea.KeyEsc {
		if v.route == "chatgpt" {
			m.resetProvider(v)
			return nil
		}
		m.secondary = nil
		return nil
	}
	if v.picker != nil && v.pin.Model == "" {
		selected, retry := v.picker.choose(key)
		if retry {
			v.picker.cancel()
			m.startProviderDiscovery(v)
		}
		if selected != "" {
			m.reviewProvider(v, selected)
		}
		v.refresh()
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
				if value == "chatgpt" {
					m.startProviderDiscovery(v)
				}
			}
			v.refresh()
			return nil
		}
		m.reviewProvider(v, value)
	case tea.KeyF3:
		if !m.providerAccountReady(v) {
			return nil
		}
		if m.discoveryWorkers > 0 {
			v.detail = "Waiting for cancelled model discovery; retry the action when it finishes."
			v.refresh()
			return nil
		}
		if v.save == nil {
			return nil
		}
		save := v.save
		v.save = nil
		v.detail = "Saving default route…"
		v.refresh()
		m.runSetup(func(ctx context.Context) tea.Msg { return providerFinished{err: save(ctx)} })
	case tea.KeyF4:
		if !m.providerAccountReady(v) {
			return nil
		}
		if m.discoveryWorkers > 0 {
			v.detail = "Waiting for cancelled model discovery; retry the action when it finishes."
			v.refresh()
			return nil
		}
		if v.pin.Model == "" {
			return nil
		}
		pin, cfg := v.pin, m.providerConfig
		cfg.Workspace = m.session.WorkspacePath()
		v.detail = "Opening new session…"
		v.refresh()
		m.runSetup(func(ctx context.Context) tea.Msg {
			candidate, err := core.OpenCompletedSetup(ctx, cfg, pin)
			m.setupCandidate = candidate
			return providerFinished{opening: true, err: err}
		})
	default:
		return v.Update(key)
	}
	return nil
}

func (m *model) reviewProvider(v *providerView, model string) {
	if !m.providerAccountReady(v) {
		return
	}
	// providerConfig contains environment/dependencies, not invocation flags or grants.
	cfg := m.providerConfig
	cfg.Workspace = m.session.WorkspacePath()
	review, err := core.ReviewSetup(m.ctx, cfg, core.SetupSelection{Route: v.route, Model: model, ExpectedPlanAccount: v.account})
	if err != nil {
		v.detail = "Provider selection refused: " + safeText(err.Error())
	} else if !review.Ready {
		v.detail = "Provider selection refused: " + safeText(review.Reason)
	} else {
		v.pin, v.save = review.Route, review.Save
		v.detail = "Selected: " + safeText(strings.Join([]string{v.pin.Provider, v.pin.Endpoint, v.pin.Account, v.pin.Model}, " · ")) + "\n"
		if review.SaveError != nil {
			v.detail += "Save as default unavailable: " + safeText(review.SaveError.Error()) + "\n"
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
