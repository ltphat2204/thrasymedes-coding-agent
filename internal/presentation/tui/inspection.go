package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	core "thrasymedes/internal/usecase/session"
)

func inspectionCommands() []localCommand {
	return []localCommand{
		{"/context", "Inspect loaded context, skill and MCP information (idle only)", func(m *model) tea.Cmd { return m.inspectContext() }},
		{"/trace", "Browse bounded tool traces; /trace REFERENCE opens detail (idle only)", func(m *model) tea.Cmd { return m.inspectTraces("") }},
		{"/agents", "Inspect bounded child identities and active/recorded/unknown status", func(m *model) tea.Cmd { return m.inspectAgents() }},
	}
}
func (m *model) inspectionIdle() bool {
	if m.active || m.closing {
		m.screen.Append("Inspection is available only while idle; Stop and wait for the terminal outcome.")
		return false
	}
	return true
}
func tokenCount(n *int64) string {
	if n == nil {
		return "unknown"
	}
	return fmt.Sprint(*n)
}
func (m *model) inspectContext() tea.Cmd {
	if !m.inspectionIdle() {
		return nil
	}
	v, err := m.session.InspectContext()
	if err != nil {
		m.showView("Context inspection", "Unavailable: "+safeText(err.Error()))
		return nil
	}
	usage := "unknown"
	if u := v.ProviderUsage; u != nil {
		usage = fmt.Sprintf("latest recorded response only: input %s · output %s · total %s", tokenCount(u.InputTokens), tokenCount(u.OutputTokens), tokenCount(u.TotalTokens))
	}
	lines := []string{"Session: " + safeText(v.SessionID), fmt.Sprintf("Estimated input: %d · soft limit: %d", v.EstimatedInput, v.SoftLimit), safeText(v.EstimateNote), "Provider usage: " + usage, "Active skill: " + safeText(v.ActiveSkill), "MCP resources: " + safeText(v.MCPResources)}
	for _, c := range v.Contributors {
		lines = append(lines, fmt.Sprintf("%s: %d estimated tokens", safeText(c.Kind), c.EstimatedInput))
	}
	m.showView("Context inspection", strings.Join(lines, "\n"))
	return nil
}
func (m *model) inspectTraces(reference string) tea.Cmd {
	if !m.inspectionIdle() {
		return nil
	}
	if reference != "" {
		m.showInspectionPages("Trace detail", func(cursor string) (string, string, error) {
			offset, _ := strconv.Atoi(cursor)
			page, err := m.session.InspectTrace(reference, offset, core.InspectionPageBytes)
			next := ""
			if page.More {
				next = strconv.Itoa(page.NextOffset)
			}
			return fmt.Sprintf("Offset: %d · %d bytes\n%s", offset, len(page.Text), safeText(page.Text)), next, err
		})
		return nil
	}
	m.showInspectionPages("Tool traces", func(cursor string) (string, string, error) {
		page, err := m.session.InspectTraces(cursor, core.InspectionPageItems)
		lines := []string{"Open detail with /trace REFERENCE after Esc."}
		if len(page.References) == 0 {
			lines = append(lines, "No recorded tool traces.")
		}
		for _, r := range page.References {
			lines = append(lines, safeText(r.ID+" · "+r.Tool))
		}
		return strings.Join(lines, "\n"), page.Next, err
	})
	return nil
}
func (m *model) inspectAgents() tea.Cmd {
	m.showInspectionPages("Child sessions", func(cursor string) (string, string, error) {
		page, err := m.session.InspectChildren(cursor, core.InspectionPageItems)
		var lines []string
		if len(page.Children) == 0 {
			lines = append(lines, "No admitted child sessions.")
		}
		for _, r := range page.Children {
			active := "controller status unknown"
			if r.ControllerKnown {
				active = "no active controller observed"
			}
			if r.ControllerKnown && r.ControllerActive {
				active = "active controller; work outcome is not implied"
			}
			lines = append(lines, safeText(r.ID+" · "+r.Status+" · "+active))
		}
		return strings.Join(lines, "\n"), page.Next, err
	})
	return nil
}

// Each navigation replaces the displayed page. Retain only a bounded cursor
// history, never old trace content; Esc is owned by the existing local-view hook.
type inspectionPages struct {
	*textView
	load         func(string) (string, string, error)
	cursor, next string
	previous     []string
}

func (m *model) showInspectionPages(title string, load func(string) (string, string, error)) {
	m.showView(title, "")
	v := &inspectionPages{textView: m.secondary.(*textView), load: load}
	v.refresh()
	m.secondary = v
}
func (v *inspectionPages) refresh() {
	content, next, err := v.load(v.cursor)
	if err != nil {
		content = "Unavailable: " + safeText(err.Error())
		next = ""
	}
	v.next = next
	v.content = "n next page · p previous page · Esc transcript\n" + content
	v.textView.Update(tea.WindowSizeMsg{Width: v.viewport.Width, Height: v.viewport.Height + 2})
	v.viewport.GotoTop()
}
func (v *inspectionPages) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "n":
			if v.next != "" {
				v.previous = append(v.previous, v.cursor)
				if len(v.previous) > 64 {
					v.previous = v.previous[1:]
				}
				v.cursor = v.next
				v.refresh()
			}
			return nil
		case "p":
			if len(v.previous) != 0 {
				v.cursor = v.previous[len(v.previous)-1]
				v.previous = v.previous[:len(v.previous)-1]
				v.refresh()
			}
			return nil
		}
	}
	return v.textView.Update(msg)
}
