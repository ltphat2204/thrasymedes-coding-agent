# 05: Share explicit session auto-write across CLI and TUI

**What to build:** When starting a fresh session, explicitly opt into direct file editing by the main agent without per-edit prompts. Show the mode and completed diff in the TUI. The shared Tool Broker enforces the same scope in both presentations.

**Blocked by:** 04 — Resume a saved CLI or TUI session by ID.

**Status:** resolved

## Approved test seams

Production CLI/TUI entrypoints through deterministic PTYs and the shared Tool Broker, with independent workspace bytes, checkpoint and journal assertions (user-approved). No live inference, account operations, or private evaluation.

- [x] Exercise both presentations under default and opt-in modes. An eligible direct edit in an opted-in session updates the file without a prompt and records an attributable checkpoint with durable start and completion. Evidence distinguishes the session authorization from individual human approval.
- [x] Default mode still requires individual edit approval. Show the completed edit and identify the opt-in mode without calling it per-edit approval.
- [x] Scope, staleness, writer leases and recovery rules continue to apply. Nested Code Mode edits, child-session edits, and restore keep their existing policies.
- [x] Command admission and approval are unchanged; a denied command never starts and an unavailable command is not made available by auto-write. Commit and push remain separately proposal-bound.
- [x] Reopen an opted-in session from either presentation. No action runs automatically and new edits do not inherit the opt-in.

## Answer

Implemented explicit fresh-session `--auto-write` for CLI and TUI through shared session configuration and direct main-agent Tool Broker policy. Distinct `edit.authorized` evidence is not a human approval; completed exact pre/postimages and active mode remain visible. Existing validation, workflow boundaries, mutation leases, durable ordering/checkpoints and recovery remain; nested/child edits, restore, command admission and Git policies are unchanged. All four CLI/TUI resume combinations return to per-edit approval and preserve a user sentinel without replay; explicit resume opt-in is refused.

[Evidence, red→green history, effects/oracles, verification and ticket-06 handoff](../05-auto-write-evidence.md). Full suite and feature/core race gates pass. Broad vet still reports eight existing unkeyed literals in unchanged files; vet with only that analyzer disabled passes. Offline development evidence only: no live inference/account actions, private eval, original-worktree modification or M9 acceptance claim.

## Comments

- Claimed in isolated `/tmp/thras-m9-05` on `m9/05-auto-write`; user supplied/approved the production deterministic PTY + broker seams. Additive TUI changes coordinated with ticket 06; shared ATS/milestone criteria intentionally untouched.
- Integration follow-up: separate `--no-ff` merge complete; [combined 05/06 evidence](../05-06-integration-evidence.md) verifies grant/status reset across browser selection, return to the original session and explicit reopen. Focused combined production tests, ten tracer race repetitions, core races and boundaries pass; broad vet remains the same eight unchanged-file diagnostics. No live acceptance claimed.
