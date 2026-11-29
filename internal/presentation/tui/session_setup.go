package tui

import (
	"fmt"
	"os"

	core "thrasymedes/internal/usecase/session"
)

// presentSession shares only presentation/capability setup. Callers retain the
// explicit fresh/resume lifecycle and never copy invocation grants on a switch.
func (m *model) presentSession(label, notice string, unknown []core.Unknown) {
	s := m.session
	m.screen.SetMode(s.EditMode())
	m.screen.Append(label + safeText(s.ID()))
	pinned := s.PinnedRoute()
	m.screen.Append("Route: " + safeText(pinned.Provider+" · "+pinned.Endpoint+" · "+pinned.Account+" · "+pinned.Model))
	m.screen.Append("Workspace: " + safeText(s.WorkspacePath()))
	if notice != "" {
		m.screen.Append(notice)
	}
	for _, action := range unknown {
		text := fmt.Sprintf("Unknown tool outcome: %q (start %s) has no recorded result.", action.Name, action.ID)
		if action.Path != "" {
			text += fmt.Sprintf(" Affected path: %q.", action.Path)
		}
		m.screen.Append(safeText(text))
	}
	if len(unknown) != 0 {
		m.screen.Append("Inspect the workspace before giving a fresh instruction. No retry or rollback will run automatically.")
	}
	// Match the CLI's shared capability verification, outside active turns.
	executable, codeErr := os.Executable()
	if codeErr == nil {
		codeErr = s.VerifyCodeMode(m.ctx, executable)
	}
	if codeErr != nil {
		m.screen.Append("Code Mode unavailable; direct tools remain available: " + safeText(codeErr.Error()))
	}
	if s.GitBacked() {
		m.screen.Append("Git boundary: model-requested project checks, language servers and MCP are unavailable; verify independently.")
	}
	if s.WorkspaceMode() == "worktree" {
		m.screen.Append("Managed worktree: " + safeText(s.WorkspacePath()))
	}
}
