# 01: Open the TUI with pre-session connection setup

**What to build:** Run bare `thras` or `thras tui` through the same fresh-session startup flow. A usable explicit invocation route or saved default opens chat; missing local prerequisites lead to a usable setup screen instead of exiting before the user can configure access.

**Blocked by:** None (can start immediately).

**Status:** resolved

**Traceability:** M9.1-AC-01/02; START-01/02; user stories 1–11, 33–34, 36–37.

- [x] Demonstrate both production entrypoints through real PTYs. A locally usable saved default or explicit invocation route opens a fresh session without a turn; neither entrypoint automatically resumes the latest session. Explicit route flags remain invocation-only and invalid explicit choices never silently fall back.
- [ ] Without a usable default or local credential/model prerequisites, show setup and a visibly disabled composer. An ambient API credential and implicit model alone do not count as an explicitly saved TUI route choice. Existing line-oriented CLI implicit-default behavior remains unchanged.
- [x] Shared bounded startup assessment supplies non-secret route/readiness metadata without presentation configuration or journal parsing. Do not create a session journal, turn, workspace writer lease or managed worktree during setup; prove absence independently of the screen.
- [x] Opening setup, selecting draft fields, typing composer input and abandoning setup make no browser, catalog, probe or inference request and do not save configuration. Display local readiness without claiming remote authentication or model/tool compatibility.
- [ ] Preserve help, ordinary subcommands, root flag errors and CLI output contracts. Ordinary non-TTY subprocess tests prove a nonzero result and line-oriented CLI guidance without network, browser or session effects; do not silently choose another execution mode.
- [x] Setup supports resize and exit/signal terminal restoration without assuming a session exists. Keep one shared session lifecycle, account management seam and Tool Broker; later tickets complete credential acquisition and durable setup actions.

## Answer

Merged `f8810fe2` in `459f5a7b`. The [production startup suite](../../../cmd/thras/tui_startup_test.go) passed with `GOPROXY=off GOSUMDB=off go test -count=1 -v ./cmd/thras -run '^TestTUIStartupProduction$'`. Real PTYs verified both entrypoints, fresh header-only journals with distinct session IDs, and a temporary explicit route that did not replace the saved default. The invalid-provider case refused startup without adding a journal. Missing defaults, aliases and credentials led to setup; the ambient test API key did not bypass it.

Setup verified disabled input, local-only draft readiness, resize, and terminal restoration on Ctrl-D and SIGTERM. Independent checks found no session state, config writes, writer lease, worktree/task refs, browser invocation, or provider requests. Source inspection confirmed that [startup assessment](../../../internal/usecase/session/startup.go) returns local metadata without opening a journal, and [the TUI](../../../internal/presentation/tui/run.go) uses the existing session lifecycle and management seam rather than creating a separate broker.

Verification gaps (unchecked items): the suite confirmed non-TTY exit code 2 with CLI guidance and no side effects, plus root/TUI help and root flag errors. It did not run ordinary line-oriented commands to verify implicit default behavior or broader subcommand/output compatibility. No live provider operations or full regression suite were run.
