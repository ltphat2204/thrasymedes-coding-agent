package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	core "thrasymedes/internal/usecase/session"
)

type setupSaved struct{ err error }
type setupOpened struct{ err error }

func (m *model) updateSetupEvent(msg tea.Msg) tea.Cmd {
	v := m.setup
	switch msg := msg.(type) {
	case setupLoginFinished:
		m.cancelSetup()
		m.cancelSetup = nil
		if m.closing {
			if m.discoveryWorkers > 0 {
				return m.bridge.next
			}
			return tea.Quit
		}
		v.finishLogin(msg.account, msg.err)
		return m.bridge.next
	case setupSaved:
		m.cancelSetup()
		m.cancelSetup = nil
		if m.closing {
			return tea.Quit
		}
		if msg.err != nil {
			v.pending = ""
			v.reason = "Default not confirmed: " + msg.err.Error()
			v.refresh()
			return m.bridge.next
		}
		v.pending = "Default saved · opening fresh session…"
		cfg, selected := m.setupConfig, v.selected
		m.runSetup(func(ctx context.Context) tea.Msg {
			candidate, err := core.OpenCompletedSetup(ctx, cfg, selected)
			m.setupCandidate = candidate
			return setupOpened{err}
		})
		return m.bridge.next
	case setupOpened:
		m.cancelSetup()
		m.cancelSetup = nil
		if m.closing {
			return tea.Quit
		}
		if msg.err == nil {
			m.session = m.setupCandidate
			m.setupCandidate = nil
			if m.width > 0 && m.height > 0 {
				m.screen, _ = m.screen.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			}
			msg.err = m.configureSession(m.setupConfig)
			if msg.err == nil {
				m.setup = nil
				return m.bridge.next
			}
			m.session.Close()
			m.session = nil
		}
		v.pending = ""
		v.reason = "Default saved, but the fresh session could not be opened. Resolve the local workspace or session error, then restart or reselect."
		v.refresh()
		return m.bridge.next
	case tea.KeyMsg:
		if m.closing {
			return nil
		}
		if v.route == "chatgpt" && v.selected.Model != "" && v.planAccount != v.activePlanAccount() {
			v.reset()
			v.reason = "ChatGPT connection changed. Choose a route again."
			v.refresh()
			return nil
		}
		if v.route == "chatgpt" && !m.closing {
			if msg.Type == tea.KeyF2 && v.pending == "" {
				m.startSetupLogin()
				return nil
			}
			if v.planLoginPending {
				switch msg.Type {
				case tea.KeyEsc:
					m.cancelSetup()
					v.pending = "ChatGPT sign-in cancellation pending · waiting for outcome"
				case tea.KeyEnter, tea.KeyF2:
					v.pending = "ChatGPT sign-in pending · input ignored; wait for outcome or exit"
				default:
					return v.Update(msg)
				}
				return nil
			}
		}
		if msg.Type == tea.KeyEnter && v.save != nil && v.pending == "" {
			if m.discoveryWorkers > 0 {
				v.reason = "Waiting for cancelled model discovery to finish. Complete setup remains explicit."
				v.refresh()
				return nil
			}
			save := v.save
			v.save = nil // Failure requires an explicit reset/review; no implicit retries.
			v.pending = "Saving default route…"
			m.runSetup(func(ctx context.Context) tea.Msg { return setupSaved{save(ctx)} })
			return nil
		}
	}
	choosingRoute := v.route == ""
	cmd := v.Update(msg)
	if choosingRoute && v.route == "chatgpt" && v.planAccount == "" && !m.closing {
		m.startSetupLogin()
	}
	return cmd
}

func (m *model) runSetup(work func(context.Context) tea.Msg) {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelSetup = cancel
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		m.bridge.send(work(ctx))
	}()
}
