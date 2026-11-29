package tui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	management "thrasymedes/internal/usecase/provider"
	core "thrasymedes/internal/usecase/session"
)

type setupLoginFinished struct{ err error }

func (m *model) activePlanAccount() string {
	_, active, err := m.providers.ListChatGPTRegistrations()
	if err != nil || !m.providers.ValidChatGPTAccountID(active) {
		return ""
	}
	return active
}

func (v *setupView) loadPlanAccount() {
	v.accountConfirmed = false
	v.planAccount = v.activePlanAccount()
	v.input.Prompt = "Account > F2 to sign in"
	if v.planAccount != "" {
		v.input.Prompt = "Account > Enter to select the active registration"
	}
}

func (v *setupView) confirmPlanAccount() {
	active := v.activePlanAccount()
	switch {
	case active == "":
		v.loadPlanAccount()
		v.reason = "No active ChatGPT registration. Use F2 to sign in, or select an existing registration with thras accounts use."
	case active != v.planAccount:
		v.loadPlanAccount()
		v.reason = "Active ChatGPT account changed. Review the account and press Enter to select it."
	default:
		v.accountConfirmed = true
		v.input.Prompt = "Model ID > "
	}
	v.refresh()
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
		_, err := m.providers.LoginChatGPT(ctx, management.ChatGPTLoginOptions{})
		return setupLoginFinished{err}
	})
}

func (v *setupView) finishLogin(err error) {
	v.planLoginPending = false
	v.pending = ""
	switch {
	case errors.Is(err, context.Canceled):
		v.reason = "ChatGPT sign-in cancelled. Draft and default unchanged."
	case err != nil:
		v.reason = "ChatGPT sign-in failed. Use F2 to retry; no automatic fallback."
	default:
		// Preserve the non-secret draft but require confirmation of the current
		// registration before it can be saved, even if login returned the same ID.
		if v.selected.Model != "" {
			v.input.SetValue(v.selected.Model)
		}
		v.selected, v.save = core.PinnedModelRoute{}, nil
		v.loadPlanAccount()
		v.reason = "ChatGPT sign-in succeeded. Connection remembered; default unchanged."
	}
	v.refresh()
}
