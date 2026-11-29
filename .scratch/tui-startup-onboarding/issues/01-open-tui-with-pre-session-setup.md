# 01: Open the TUI with pre-session connection setup

**What to build:** Run bare `thras` or `thras tui` through the same fresh-session startup flow. A usable explicit invocation route or saved default opens chat; missing local prerequisites lead to a usable setup screen instead of exiting before the user can configure access.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

**Traceability:** M9.1-AC-01/02; START-01/02; user stories 1–11, 33–34, 36–37.

- [ ] Demonstrate both production entrypoints through real PTYs. A locally usable saved default or explicit invocation route opens a fresh session without a turn; neither entrypoint automatically resumes the latest session. Explicit route flags remain invocation-only and invalid explicit choices never silently fall back.
- [ ] Without a usable default or local credential/model prerequisites, show setup and a visibly disabled composer. An ambient API credential and implicit model alone do not count as an explicitly saved TUI route choice. Existing line-oriented CLI implicit-default behavior remains unchanged.
- [ ] Shared bounded startup assessment supplies non-secret route/readiness metadata without presentation configuration or journal parsing. Do not create a session journal, turn, workspace writer lease or managed worktree during setup; prove absence independently of the screen.
- [ ] Opening setup, selecting draft fields, typing composer input and abandoning setup make no browser, catalog, probe or inference request and do not save configuration. Display local readiness without claiming remote authentication or model/tool compatibility.
- [ ] Preserve help, ordinary subcommands, root flag errors and CLI output contracts. Ordinary non-TTY subprocess tests prove a nonzero result and line-oriented CLI guidance without network, browser or session effects; do not silently choose another execution mode.
- [ ] Setup supports resize and exit/signal terminal restoration without assuming a session exists. Keep one shared session lifecycle, account management seam and Tool Broker; later tickets complete credential acquisition and durable setup actions.
