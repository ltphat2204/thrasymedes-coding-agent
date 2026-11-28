# M9 full-screen TUI — working decisions

## Notes

The [working spec](spec.md) and individually numbered [issues](issues/) define delivery scope. This map records resolved-ticket context pointers, not milestone acceptance.

## Decisions-so-far

- [01 — macOS toolkit spike](issues/01-spike-bubble-tea-on-macos.md): retain Bubble Tea v1.3.10 / Bubbles v0.21.0. Real macOS controlling-PTY tests demonstrated composer input, simulated streaming, sticky scrollback, resize/reflow and restoration on normal/Ctrl-C/SIGINT/SIGTERM exit. Reuse the small presentation-only `tui.Screen`; do not copy the probe's timer/quit policy into the shared application lifecycle. [Evidence, limits and handoff](01-toolkit-spike-evidence.md). No inference/account actions; M9 internal acceptance remains pending.

- [02 — production streaming and exact review](issues/02-stream-chat-and-review-actions.md): `thras tui` uses shared Open/Turn/Close off the UI loop and an ordered bounded/coalescing presentation bridge. Ctrl-R explicitly focuses a request-bound full review; y/n decide only there, Tab edits a local-only reason, and Enter never approves. Deterministic production-entrypoint PTYs prove actual edit/command effects, denial/staleness/cancellation, long review/resize refusal, terminal injection safety, backpressure, and joined exit cleanup. [Evidence, TDD/review fixes and next-ticket seams](02-stream-review-evidence.md). Stop-and-stay, ID-based resume, auto-write and local views are covered by completed tickets 03–06 below; M9 acceptance remains pending.

- [03 — Stop and stay in the session](issues/03-stop-active-turn.md): Ctrl-S cancels only the active turn, preserving transcript/draft/session; stopping lasts until shared core returns. Independent process/flock/receipt evidence and a controlled real pipe-drain window prove cleanup is not claimed early. Ctrl-D/C and SIGINT/SIGTERM cancel, join and restore the terminal. [Evidence, recovery of prior work and limits](03-stop-evidence.md). Completed ticket 04 separately demonstrates interrupted/unknown-outcome display and no-replay on reopen; no M9 acceptance is claimed.

- [04 — ID-based resume and no replay](issues/04-resume-session-by-id.md): `thras tui --resume SESSION_ID` uses shared Open/UnknownOutcomes, preserving original workspace, route/account and exclusive controller ownership. Reopen alone starts no turn or gate continuation. Deterministic production PTYs prove CLI/TUI history parity, busy/drift refusal, pending/approved gate inactivity, durable-edit sentinel preservation with no second effect, and explicit missing-result unknown recovery. [Evidence and limits](04-resume-evidence.md); repeated tests, targeted race and full regression pass. No live M9 acceptance claimed.

- [05 — shared fresh-invocation auto-write](issues/05-share-session-auto-write.md): CLI/TUI `--auto-write` grants only otherwise-valid direct main-agent edits in the shared broker. Distinct authorization receipts, durable start/result and checkpoints remain; completed exact changes and mode are visible. Real PTYs/broker regressions prove protected nested/child/command/Git policies, staleness/leases/unknown recovery and all four CLI/TUI resume combinations without inherited authority. [Evidence, passing suite/race gates, known baseline vet diagnostics and additive ticket-06 handoff](05-auto-write-evidence.md). No live M9 acceptance claimed.

- [06 — local commands and bounded sessions](issues/06-discover-commands-and-browse-sessions.md): `/help` advertises only implemented commands; unknown slash input is never a model prompt; `/sessions` consumes a bounded shared summary query, not journal records. Idle-only selection reopens a chosen non-latest saved workspace/route without inference or gate advancement, preserves the original controller on busy refusal, and releases current ownership on exit. `Esc` returns from secondary views. [TDD, full regression/race evidence, bounded-scan limits and reusable 07–10 seams](06-commands-evidence.md). The deferred 05/06 patch is now applied and extended: [combined integration evidence](05-06-integration-evidence.md) proves mode/grant reset on selection, return to the original session and explicit reopen, including ten race repetitions. No live M9 acceptance is claimed.

- Tickets 05/06 were merged separately with `--no-ff`, retaining additive map/startup changes. [Combined production TUI/auto-write, core race, grant-drop tracer and boundary verification](05-06-integration-evidence.md) passes; broad vet retains eight known diagnostics in unchanged files.

## Fog

- Tickets 03/04 were merged separately and their shared run/model lifetime reviewed; [focused integration verification](03-04-integration-evidence.md) passes. Offline toolkit, streaming/review, Stop and ID-based resume evidence do not establish release-binary preflight or real-task M9 acceptance; see the remaining tickets and [milestone](../../docs/milestones/0011-full-screen-tui.md).
