package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"thrasymedes/internal/usecase/agent"
)

const maxReviewBytes = 128 * 1024

// The one-shot channel belongs to one callback invocation, not a tool name or
// a reusable global yes/no slot. The shared executor still rechecks context,
// mutation leases and the actual reviewed workspace before execution.
type approval struct {
	ctx                  context.Context
	id, callID, text     string
	reply                chan agent.Decision
	viewport             viewport.Model
	reason               textinput.Model
	focusReason, seenEnd bool
	width, height        int
}

func newApproval(ctx context.Context, id, callID, review string) *approval {
	r := textinput.New()
	r.Prompt = "reason: "
	r.CharLimit = 1024
	return &approval{ctx: ctx, id: id, callID: callID, text: safeText(review), reply: make(chan agent.Decision, 1), reason: r, viewport: viewport.New(80, 22)}
}
func (a *approval) resize(width, height int) {
	a.width, a.height = width, height
	a.viewport.Width = max(1, width)
	a.viewport.Height = max(1, height-2)
	a.reason.Width = max(1, width-9)
	a.viewport.SetContent(ansi.Hardwrap(a.text, a.viewport.Width, true))
	if a.viewport.AtBottom() {
		a.seenEnd = true
	}
}
func (a *approval) usable() bool { return a.width >= 20 && a.height >= 5 && a.ctx.Err() == nil }
func (a *approval) update(msg tea.Msg) (agent.Decision, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return "", nil
	}
	if a.focusReason {
		if key.Type == tea.KeyTab || key.Type == tea.KeyEnter {
			a.focusReason = false
			a.reason.Blur()
			return "", nil
		}
		var cmd tea.Cmd
		a.reason, cmd = a.reason.Update(msg)
		return "", cmd
	}
	if key.Type == tea.KeyTab {
		a.focusReason = true
		return "", a.reason.Focus()
	}
	if a.usable() && key.Type == tea.KeyRunes && !key.Paste && len(key.Runes) == 1 {
		switch key.Runes[0] {
		case 'n':
			return agent.Denied, nil
		case 'y':
			if a.seenEnd {
				return agent.Approved, nil
			}
		}
	}
	switch key.Type {
	case tea.KeyPgUp, tea.KeyPgDown, tea.KeyUp, tea.KeyDown, tea.KeyHome, tea.KeyEnd:
		a.viewport, _ = a.viewport.Update(msg)
		// viewport's default Home/End mapping is not uniform across terminals.
		if key.Type == tea.KeyHome {
			a.viewport.GotoTop()
		}
		if key.Type == tea.KeyEnd {
			a.viewport.GotoBottom()
		}
		if a.viewport.AtBottom() {
			a.seenEnd = true
		}
	}
	return "", nil
}
func (a *approval) view() string {
	status := fmt.Sprintf("REVIEW %s · y approve · n deny · Tab reason · Esc composer", safeText(a.callID))
	if !a.usable() {
		status = "Review disabled: terminal too small or request canceled"
	} else if !a.seenEnd {
		status = "Read full review: PgDn / End · approval disabled until end"
	}
	footer := "optional reason (local only): " + safeText(a.reason.Value())
	if a.focusReason {
		footer = a.reason.View()
		status = "Reason input · y/n are text · Enter/Tab returns to decision"
	}
	return a.viewport.View() + "\n" + ansi.Truncate(strings.ReplaceAll(footer, "\n", " "), max(1, a.width), "") + "\n" + ansi.Truncate(status, max(1, a.width), "")
}
