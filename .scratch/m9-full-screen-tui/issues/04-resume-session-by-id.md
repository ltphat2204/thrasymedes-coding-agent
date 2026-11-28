# 04: Resume a saved CLI or TUI session by ID

**What to build:** Open a saved session in the TUI by ID, keep its pinned model route and workspace, and continue without replay. The same session remains readable and usable in the CLI.

**Blocked by:** 02 — Stream chat and review actions in thras tui.

**Status:** resolved

- [x] Reopen an existing CLI session in the TUI and verify CLI can read the resulting session history. Reopen alone does not run a turn, resolve a human gate, or switch route or account.
- [x] Show a busy state if another invocation holds the session; do not take over or attach to its active turn.
- [x] Interrupt after a durable approved edit, modify the workspace with a sentinel user change, and reopen. Verify the sentinel survives and there is no second tool start or workspace effect.
- [x] Reopen a session with a missing tool result. Report an unknown tool outcome, without automatic retries, rollback, or treating it as completed.

## Answer

Implemented `thras tui --resume SESSION_ID` through the shared lifecycle, preserving the saved workspace and route/account checks and exclusive controller lease. Idle reopen neither starts a turn nor resolves/advances pending or approved human gates. Shared unknown outcomes are explicitly displayed; no automatic retry or rollback is introduced.

[Evidence and limits](../04-resume-evidence.md): production-entrypoint deterministic PTYs verify CLI → TUI → CLI history/identity, route/account/workspace/check drift refusal, busy ownership in both directions, human-gate inactivity, sentinel preservation after a durable approved edit and interruption, and missing-result unknown recovery readable in CLI. Original uncommitted implementation/tests/red logs retained; seven resume tests pass ten repetitions; targeted race and full `go test ./...` regression pass on macOS arm64. No live inference/account actions or M9 acceptance claimed.
