# M9 full-screen TUI — working decisions

## Notes

The [working spec](spec.md) and individually numbered [issues](issues/) define delivery scope. This map records resolved-ticket context pointers, not milestone acceptance.

## Decisions-so-far

- [01 — macOS toolkit spike](issues/01-spike-bubble-tea-on-macos.md): retain Bubble Tea v1.3.10 / Bubbles v0.21.0. Real macOS controlling-PTY tests demonstrated composer input, simulated streaming, sticky scrollback, resize/reflow and restoration on normal/Ctrl-C/SIGINT/SIGTERM exit. Reuse the small presentation-only `tui.Screen`; do not copy the probe's timer/quit policy into the shared application lifecycle. [Evidence, limits and handoff](01-toolkit-spike-evidence.md). No inference/account actions; M9 internal acceptance remains pending.

## Fog

- This toolkit result does not establish application integration, permissions, Stop/recovery, or real-task M9 acceptance; see the remaining tickets and [milestone](../../docs/milestones/0011-full-screen-tui.md).
