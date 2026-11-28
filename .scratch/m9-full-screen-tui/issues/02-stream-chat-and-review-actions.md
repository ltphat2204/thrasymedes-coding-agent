# 02: Stream chat and review actions in thras tui

**What to build:** Open `thras tui`, start a session, send a prompt, and watch model and tool progress in a transcript. Review an exact edit or allowed command before deciding, using the same application lifecycle and Tool Broker as the CLI.

**Blocked by:** 01 — Spike Bubble Tea on macOS.

**Status:** resolved

- [x] Production entrypoint through a PTY: stream a deterministic turn, scroll and resize without restarting it, and keep typed decisions and terminal outcomes under backpressure. Render untrusted terminal output as text.
- [x] Show the exact pre-effect diff or command. Long reviews are inspectable via scrolling or paging; an uninspectable review cannot be approved.
- [x] `y` and `n` only decide the focused request; `Tab` opens optional reason input, where those keys are ordinary text. The reason does not enter the model transcript. Composer Enter does not approve; no `other` decision.
- [x] Verify approval affects only the matching action; a denial, stale decision, or canceled request does not change files or start the command.
- [x] Without a TTY, tell the user to use the line-oriented CLI. Preserve CLI behavior and machine-readable output; no separate TUI loop for agent execution and no direct journal reads.

## Answer

Implemented the offline production vertical slice in `/tmp/thras-m9-02` on `m9/02-stream-review`, starting from integration tip `6c66bdd` after confirming ancestry. [Evidence and TDD/review record](../02-stream-review-evidence.md) links the actual red failures, final full-suite/race/guard logs, externally observed effects and remaining limits. [User-facing controls](../../../README.md#full-screen-tui--streaming-and-exact-action-review).

Shared Open/Turn/Close runs outside the UI loop. The bounded ordered bridge coalesces only transient text and retains decisions/results/final outcomes, with complete response/terminal-text fallback. Ctrl-R explicitly focuses the exact request; Tab edits a local-only optional reason; no reason enters the model/journal, no Enter approves, and no stale/canceled/tiny-layout decision can execute. Production TUI never reads the journal. Existing shared authorization and CLI/JSONL behavior are unchanged.

Final source verification: `go test ./... -count=1` pass; `go test -race ./cmd/thras -run '^TestTUI' -count=3 -v` pass (12 top-level tests, 13 actual PTY scenarios plus no-TTY per repetition); architecture guards and vet pass. Actual workspace bytes, configured subprocess effects/cleanup, durable approval/start/result/final receipts, session lease release and exact terminal restoration are checked. Independent review's capped-failed-stream P2 has a red→green production PTY regression and is fixed.

No blocker for ticket 02. Reasons are deliberately labeled local-only, not persistent audit reasons. Stop-and-stay, resume/recovery UI, auto-write and secondary screens remain later tickets; no live inference, account changes, private fixture use or M9 acceptance is claimed. Ran `git merge integration/m9-full-screen-tui` in this worktree: already up to date at `6c66bdd`; integration ancestry reconfirmed. No merge into the original worktree was performed.
