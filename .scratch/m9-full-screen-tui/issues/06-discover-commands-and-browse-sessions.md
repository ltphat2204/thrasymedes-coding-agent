# 06: Discover slash commands and browse saved sessions

**What to build:** Use `/help` in the composer to discover available local commands and `/sessions` to select a saved session. Keep secondary screens off the default transcript.

**Blocked by:** 04 — Resume a saved CLI or TUI session by ID.

**Status:** resolved

Claimed on `m9/06-commands` in `/tmp/thras-m9-06`. Approved TDD seams: production TUI entrypoint through PTY with deterministic provider; shared bounded saved-session query. No live inference/account actions/private eval. Graph navigation uses the existing read-only main-worktree graph (pre-refactor paths verified against current source).

- [x] `/help` lists available commands; unknown slash commands show a local error without submitting a model turn. Ordinary prompts still reach the model.
- [x] `/sessions` uses a bounded application query and lets the developer reopen a chosen non-latest session, showing its identity and saved workspace/route without submitting a turn or resolving a gate.
- [x] `Esc` closes the secondary view and returns to the transcript. Opening a view grants no new authority and does not parse the journal in presentation.

## Answer

Implemented the local command registry/secondary-view seam and typed bounded shared saved-session query. TUI selects a non-latest session under shared resume validation with saved workspace/route, acquires and validates its lease before releasing the old idle controller, preserves the old controller on busy refusal, and joins/closes the currently selected session on exit. Neither opening a view nor selecting a saved session dispatches inference or gate continuation. Active-turn session switching is refused.

[Evidence, query bounds, TDD cycles and 07–10 handoff](../06-commands-evidence.md). Full offline regression passes with a 360s package deadline; targeted race and ten PTY repetitions pass. Latest integration base is `7c4ffe1`; no shared ATS/milestone edit or live acceptance claim.

## Comments

The parallel coordinator requested a green standalone 06 branch rather than waiting for 05. Fresh resume Config explicitly excludes invocation grants; the apply-ready [05/06 mode-reset and independent edit-denial tracer patch](../evidence/06-auto-write-switch.patch) is retained for the merger, since 05's `EditMode`/`SetMode` APIs are not present at this integration base. Combined 05/06 evidence is not claimed here.

Integration follow-up: the deferred patch is now applied after separate `--no-ff` merges. [Combined integration evidence](../05-06-integration-evidence.md) records grant/status reset on selection, return to the original auto-write session and explicit reopen, plus passing combined production tests, ten tracer race repetitions, core races and boundary checks. Historical branch-only limits above remain; no live M9 acceptance claimed.
