package tui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	management "thrasymedes/internal/usecase/provider"
	core "thrasymedes/internal/usecase/session"
)

type setupLoginFinished struct {
	account string
	err     error
}

func (m *model) startSetupLogin() {
	v := m.setup
	if m.providers.Accounts == nil {
		v.reason = "ChatGPT account management unavailable."
		v.refresh()
		return
	}
	v.planLoginPending = true
	v.pending = "Waiting for ChatGPT browser sign-in · Esc cancels"
	m.runSetup(func(ctx context.Context) tea.Msg {
		account, err := m.providers.LoginChatGPT(ctx, management.ChatGPTLoginOptions{})
		return setupLoginFinished{account, err}
	})
}

func (v *setupView) finishLogin(account string, err error) {
	v.planLoginPending = false
	v.pending = ""
	switch {
	case errors.Is(err, context.Canceled):
		v.reason = "ChatGPT sign-in cancelled. Draft and default unchanged."
	case err != nil:
		v.reason = "ChatGPT sign-in failed. Use F2 to retry; no automatic fallback."
	case account == "" || account != v.activePlanAccount():
		v.reset()
		v.reason = "ChatGPT sign-in did not leave that account locally ready. Choose a route again."
	default:
		if v.selected.Model != "" {
			v.input.SetValue(v.selected.Model)
		}
		v.selected, v.save = core.PinnedModelRoute{}, nil
		v.planAccount = account
		v.reason = "ChatGPT sign-in succeeded. Connection remembered; default unchanged."
	}
	v.refresh()
}
