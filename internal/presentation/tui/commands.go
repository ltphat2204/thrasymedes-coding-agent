package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// localCommand is presentation dispatch, never a model tool or authority grant.
// Add commands here only when their behavior is implemented.
type localCommand struct {
	name, description string
	open              func(*model) tea.Cmd
}

func localCommands() []localCommand {
	commands := []localCommand{
		{"/help", "Show available local commands", func(m *model) tea.Cmd {
			var lines []string
			for _, command := range localCommands() {
				lines = append(lines, command.name+" — "+command.description)
			}
			m.showView("Local commands", strings.Join(lines, "\n"))
			return nil
		}},
		{"/logout", "Confirm disconnection of the active ChatGPT account (idle only)", func(m *model) tea.Cmd { return m.logout() }},
		{"/login", "Sign in to ChatGPT in the browser (idle only)", func(m *model) tea.Cmd { return m.login() }},
		{"/sessions", "Browse a bounded saved-session list (idle only)", func(m *model) tea.Cmd { return m.browseSessions() }},
		{"/provider", "Inspect pinned route; save a default or open a new session (idle only)", func(m *model) tea.Cmd { return m.browseProvider() }},
		{"/workflow", "Inspect workflow and exact commit gate; /workflow RUN_ID selects work (idle only)", func(m *model) tea.Cmd { return m.browseWorkflow() }},
	}
	return append(commands, inspectionCommands()...)
}

func (m *model) dispatchLocal(prompt string) tea.Cmd {
	command := strings.TrimSpace(prompt)
	if fields := strings.Fields(command); len(fields) > 1 {
		switch fields[0] {
		case "/trace":
			if len(fields) != 2 {
				m.screen.Append("Usage: /trace [REFERENCE] (not sent to model)")
				return nil
			}
			return m.inspectTraces(fields[1])
		case "/workflow":
			if len(fields) != 2 {
				m.screen.Append("Usage: /workflow [RUN_ID] (not sent to model)")
				return nil
			}
			return m.browseWorkflowRun(fields[1])
		}
	}
	for _, entry := range localCommands() {
		if command == entry.name {
			return entry.open(m)
		}
	}
	m.screen.Append("Unknown local command (not sent to model): " + safeText(command) + ". Use /help.")
	return nil
}

// localView is a narrow secondary-screen seam. It owns presentation only;
// shared application operations remain on the controller, serialized with turns.
type localView interface {
	Update(tea.Msg) tea.Cmd
	View() string
}

type textView struct {
	title, content string
	viewport       viewport.Model
}

func (m *model) showView(title, content string) {
	v := &textView{title: title, content: content, viewport: viewport.New(80, 22)}
	v.Update(tea.WindowSizeMsg{Width: max(1, m.width), Height: max(3, m.height)})
	m.secondary = v
}
func (v *textView) Update(msg tea.Msg) tea.Cmd {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		v.viewport.Width = max(1, size.Width)
		v.viewport.Height = max(1, size.Height-2)
		v.viewport.SetContent(ansi.Hardwrap(v.content, v.viewport.Width, true))
	}
	var cmd tea.Cmd
	v.viewport, cmd = v.viewport.Update(msg)
	return cmd
}
func (v *textView) View() string {
	return ansi.Truncate(v.title, v.viewport.Width, "") + "\n" + v.viewport.View() + "\n" + ansi.Truncate("Esc return to transcript · PgUp/PgDn scroll", v.viewport.Width, "")
}
