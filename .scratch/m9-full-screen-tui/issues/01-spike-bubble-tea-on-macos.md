# 01: Spike Bubble Tea on macOS

**What to build:** Demonstrate a small transcript-first terminal prototype with a composer and compact status. Use the macOS result to decide whether to adopt Bubble Tea for `thras tui`; do not build a second runtime.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] On a macOS terminal, demonstrate key input, simulated streaming, scrolling, and resize without resetting the transcript or losing the composer.
- [x] Demonstrate terminal restoration after normal exit and interruption; record what was actually run and observed.
- [x] Record a toolkit decision: retain Bubble Tea if it meets the criteria, otherwise document the concrete blocker and verify an equivalent before handing off to 02. No live inference is needed.

## Comments

- Claimed on branch `m9/01-toolkit-spike` in `/tmp/thras-m9-01`, starting at integration commit `76a19d314bd0c9d6da79e03d06ee90737da289db`. Scope is the offline presentation toolkit spike only; no inference or account actions.

## Answer

Retain **Bubble Tea v1.3.10 / Bubbles v0.21.0**. The [offline executable](../../../evals/tui-spike/README.md) and small reusable [`tui.Screen`](../../../internal/presentation/tui/screen.go) passed actual macOS 26.6.2/arm64 controlling-PTY tests for composer input, 80 simulated streaming chunks, sticky scrollback, resize/reflow (80×24 → 44×12 → 100×30), and restoration after normal exit, Ctrl-C, OS SIGINT and SIGTERM. Restoration checks actual raw-mode entry and exact pre/post terminal-state equality, plus alternate-screen/cursor/paste cleanup.

[Run record and acceptance mapping](../01-toolkit-spike-evidence.md) links the deterministic tests, TDD failures/fixes, captured three-repeat race run (including the child executable), architecture guard run, and passing full repository suite. No manual GUI inspection or real coding-task acceptance is implied. There is no toolkit blocker for ticket 02. No inference, account or core-runtime changes were made. **M9-AC-01 and M9-AC-02 remain pending.**
