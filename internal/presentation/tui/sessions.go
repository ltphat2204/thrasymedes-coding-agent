package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	core "thrasymedes/internal/usecase/session"
)

type sessionChosen struct {
	view    *sessionsView
	session core.SavedSession
}

type sessionsView struct {
	textView
	sessions  []core.SavedSession
	selected  int
	truncated bool
}

func (m *model) browseSessions() tea.Cmd {
	if m.active || m.closing || m.accountAction != nil {
		m.screen.Append("/sessions is available only while idle; Stop and wait for the terminal outcome before switching.")
		return nil
	}
	if m.querySessions == nil {
		m.screen.Append("Saved session query unavailable.")
		return nil
	}
	page, err := m.querySessions()
	if err != nil {
		m.screen.Append("Saved session query failed: " + safeText(err.Error()))
		return nil
	}
	v := &sessionsView{sessions: page.Sessions, truncated: page.Truncated}
	v.viewport = viewport.New(80, 22)
	v.title = "Saved sessions · ↑/↓ select · Enter reopen"
	v.refresh()
	v.Update(tea.WindowSizeMsg{Width: max(1, m.width), Height: max(3, m.height)})
	m.secondary = v
	return nil
}
func (v *sessionsView) refresh() {
	var lines []string
	if len(v.sessions) == 0 {
		lines = append(lines, "No resumable conversation summaries in this bounded scan.")
	} else {
		selected := v.sessions[v.selected]
		lines = append(lines, "Selected: "+selected.ID, "Workspace: "+safeText(selected.Workspace),
			"Route: "+safeText(selected.Provider+" · "+selected.Endpoint+" · "+selected.Account+" · "+selected.Model),
			"Workspace mode: "+safeText(selected.WorkspaceMode), "")
		for i, s := range v.sessions {
			marker := "  "
			if i == v.selected {
				marker = "> "
			}
			lines = append(lines, marker+s.ID+" · "+safeText(s.Model))
		}
	}
	lines = append(lines, "", fmt.Sprintf("Bounded query: up to 20 summaries; at most %d headers inspected.", core.SavedSessionScanLimit))
	if v.truncated {
		lines = append(lines, "List truncated; not a complete archive. Other known IDs can be reopened with thras tui --resume ID.")
	}
	v.content = strings.Join(lines, "\n")
	v.textView.Update(tea.WindowSizeMsg{Width: max(1, v.viewport.Width), Height: max(3, v.viewport.Height+2)})
	v.viewport.GotoTop()
}
func (v *sessionsView) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok && len(v.sessions) > 0 {
		switch key.Type {
		case tea.KeyUp:
			v.selected = max(0, v.selected-1)
			v.refresh()
			return nil
		case tea.KeyDown:
			v.selected = min(len(v.sessions)-1, v.selected+1)
			v.refresh()
			return nil
		case tea.KeyEnter:
			selected := v.sessions[v.selected]
			return func() tea.Msg { return sessionChosen{v, selected} }
		}
	}
	return v.textView.Update(msg)
}
func (m *model) switchSession(saved core.SavedSession) {
	// Recheck on delivery, not just when the view was opened. No active worker or
	// pending approval can survive a controller handoff.
	if m.active || m.closing || m.pending != nil || m.accountAction != nil {
		m.screen.Append("Session switch refused while work is active.")
		return
	}
	m.secondary = nil
	if saved.ID == m.session.ID() {
		m.screen.Append("Already controlling session: " + safeText(saved.ID))
		return
	}
	if m.openSaved == nil {
		m.screen.Append("Session switching unavailable.")
		return
	}
	m.work.Wait()
	candidate, err := m.openSaved(saved)
	if err != nil {
		m.screen.Append("Session switch refused: " + safeText(err.Error()))
		return
	}
	unknown, err := candidate.UnknownOutcomes()
	if err != nil {
		candidate.Close()
		m.screen.Append("Session switch refused: " + safeText(err.Error()))
		return
	}
	// Acquire/validate the target before releasing the old idle controller. A busy
	// or incompatible target leaves the original session and its lease intact.
	m.session.Close()
	m.session = candidate
	m.screen = NewScreen("idle · Ctrl-D exit · /help commands")
	m.screen, _ = m.screen.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	m.presentSession("Session: ", "Resumed locally; waiting for a fresh instruction. No action will be replayed.", unknown)
}
