# 04: Resume a saved CLI or TUI session by ID

**What to build:** Open a saved session in the TUI by ID, keep its pinned model route and workspace, and continue without replay. The same session remains readable and usable in the CLI.

**Blocked by:** 02 — Stream chat and review actions in thras tui.

**Status:** ready-for-agent

- [ ] Reopen an existing CLI session in the TUI and verify CLI can read the resulting session history. Reopen alone does not run a turn, resolve a human gate, or switch route or account.
- [ ] Show a busy state if another invocation holds the session; do not take over or attach to its active turn.
- [ ] Interrupt after a durable approved edit, modify the workspace with a sentinel user change, and reopen. Verify the sentinel survives and there is no second tool start or workspace effect.
- [ ] Reopen a session with a missing tool result. Report an unknown tool outcome, without automatic retries, rollback, or treating it as completed.
