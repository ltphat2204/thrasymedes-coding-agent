package tui

import (
	"context"
	"errors"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	management "thrasymedes/internal/usecase/provider"
)

// Account work is independent of a model turn but shares its controller's
// lifetime/join. Only the UI goroutine touches this state.
type accountAction struct {
	cancel context.CancelFunc
	logout bool
}
type accountFinished struct {
	action  *accountAction
	account string
	err     error
	logout  management.ChatGPTLogout
}

type logoutConsent struct {
	view     *logoutView
	approved bool
}
type logoutView struct {
	textView
	account string
}

func (v *logoutView) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok && (key.String() == "y" || key.String() == "n") {
		return func() tea.Msg { return logoutConsent{view: v, approved: key.String() == "y"} }
	}
	return v.textView.Update(msg)
}

func (m *model) logout() tea.Cmd {
	if m.active || m.closing || m.accountAction != nil {
		m.screen.Append("/logout is available only while idle; wait for active work to finish.")
		return nil
	}
	if m.providers.Accounts == nil {
		m.screen.Append("ChatGPT account management unavailable.")
		return nil
	}
	_, account, err := m.providers.ListChatGPTRegistrations()
	if err != nil {
		m.showView("ChatGPT logout", "Cannot read active ChatGPT account; logout refused.")
		return nil
	}
	if account == "" {
		m.showView("ChatGPT logout", "No active ChatGPT connection. No account change.")
		return nil
	}
	v := &logoutView{account: account}
	v.title = "Disconnect active ChatGPT account?"
	v.content = "Active account: " + safeText(account) + "\n\nDisconnect this account locally and attempt remote revocation?\nExisting session routes will not change.\ny confirms this account · n or Esc cancels · Enter does not confirm"
	v.viewport = viewport.New(80, 22)
	v.Update(tea.WindowSizeMsg{Width: max(1, m.width), Height: max(3, m.height)})
	m.secondary = v
	return nil
}

func (m *model) confirmLogout(v logoutConsent) tea.Cmd {
	// A queued key cannot authorize a dismissed or replaced confirmation.
	if m.secondary != v.view || m.active || m.closing || m.accountAction != nil {
		return nil
	}
	if !v.approved {
		m.showView("ChatGPT logout", "Logout cancelled; no account change.")
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	a := &accountAction{cancel: cancel, logout: true}
	m.accountAction = a
	m.screen.SetStatus("account operation active · waiting for outcome")
	m.showView("ChatGPT logout", "Disconnecting ChatGPT account; waiting for outcome.\nCancellation after confirmation may not undo local disconnection.")
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		defer cancel()
		// Revalidate identity immediately before the management operation; never
		// apply an old screen's consent to a different active registration.
		_, active, err := m.providers.ListChatGPTRegistrations()
		var result management.ChatGPTLogout
		if err == nil && active != v.view.account {
			err = management.ErrChatGPTAccountChanged
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			result, err = m.providers.LogoutChatGPTAccount(ctx, v.view.account)
		}
		m.bridge.publish(accountFinished{action: a, logout: result, err: err})
	}()
	return nil
}

func (m *model) login() tea.Cmd {
	if m.active || m.closing || m.accountAction != nil {
		m.screen.Append("/login is available only while idle; wait for active work to finish.")
		return nil
	}
	if m.providers.Accounts == nil {
		m.screen.Append("ChatGPT account management unavailable.")
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	a := &accountAction{cancel: cancel}
	m.accountAction = a
	m.screen.SetStatus("account operation active · waiting for browser sign-in")
	m.showView("ChatGPT sign-in", "Waiting for ChatGPT browser sign-in.\nComplete authorization in your browser, never in chat.\nEsc cancels; wait for the outcome before starting more work.")
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		defer cancel()
		account, err := m.providers.LoginChatGPT(ctx, management.ChatGPTLoginOptions{})
		m.bridge.publish(accountFinished{action: a, account: account, err: err})
	}()
	return nil
}

func (m *model) cancelAccount() {
	if a := m.accountAction; a != nil {
		a.cancel()
		m.screen.SetStatus("account cancellation pending · waiting for outcome")
		m.screen.Append("Account cancellation requested; waiting for outcome.")
	}
}

func (m *model) finishAccount(v accountFinished) tea.Cmd {
	if m.accountAction != v.action {
		return m.bridge.next
	}
	m.accountAction = nil
	m.screen.SetStatus("idle · account operation finished · Ctrl-D exit")
	text := "ChatGPT sign-in succeeded. Session route unchanged."
	if v.err != nil {
		// Adapter errors can contain OAuth URLs, tokens or browser diagnostics.
		// They are never rendered, persisted in chat, or submitted to a model.
		if errors.Is(v.err, context.Canceled) {
			text = "ChatGPT sign-in cancelled. Session route unchanged."
		} else {
			text = "ChatGPT sign-in failed. Retry /login while idle; no automatic fallback."
		}
	}
	if v.action.logout {
		switch {
		case errors.Is(v.err, management.ErrChatGPTAccountChanged):
			text = "Logout refused: active account changed. Review /logout again."
		case v.err != nil:
			text = "ChatGPT logout failed or cancelled; local disconnection not confirmed. Inspect the active account before retrying."
		case !v.logout.HadConnection:
			text = "No active ChatGPT connection."
		case v.logout.RevocationConfirmed:
			text = "ChatGPT disconnected locally.\nRemote revocation confirmed. Session route unchanged."
		default:
			text = "ChatGPT disconnected locally.\nRemote revocation not confirmed; manage app access in ChatGPT Settings.\nSession route unchanged."
		}
	}
	if v.account != "" {
		text += "\nChatGPT account ID: " + safeText(v.account)
	}
	m.screen.Append(text)
	if m.closing {
		return tea.Quit
	}
	m.showView("ChatGPT account outcome", text)
	return m.bridge.next
}
