# 02: Stream chat and review actions in thras tui

**What to build:** Open `thras tui`, start a session, send a prompt, and watch model and tool progress in a transcript. Review an exact edit or allowed command before deciding, using the same application lifecycle and Tool Broker as the CLI.

**Blocked by:** 01 — Spike Bubble Tea on macOS.

**Status:** ready-for-agent

- [ ] Production entrypoint through a PTY: stream a deterministic turn, scroll and resize without restarting it, and keep typed decisions and terminal outcomes under backpressure. Render untrusted terminal output as text.
- [ ] Show the exact pre-effect diff or command. Long reviews are inspectable via scrolling or paging; an uninspectable review cannot be approved.
- [ ] `y` and `n` only decide the focused request; `Tab` opens optional reason input, where those keys are ordinary text. The reason does not enter the model transcript. Composer Enter does not approve; no `other` decision.
- [ ] Verify approval affects only the matching action; a denial, stale decision, or canceled request does not change files or start the command.
- [ ] Without a TTY, tell the user to use the line-oriented CLI. Preserve CLI behavior and machine-readable output; no separate TUI loop for agent execution and no direct journal reads.
