# 03: Stop an active turn without exiting

**What to build:** Stop a running turn from the TUI and stay in the transcript to inspect its outcome. Cancel via the shared turn lifecycle, not by hiding progress or abandoning the turn.

**Blocked by:** 02 — Stream chat and review actions in thras tui.

**Status:** resolved

Claimed on branch `m9/03-stop`, worktree `/tmp/thras-m9-03`. Approved seam: production CLI/TUI entrypoint via real PTY and deterministic provider transport, with independent subprocess readiness/exit, workspace lease and durable receipt evidence. Reuse ticket 02's cleanup; no resume UI work (ticket 04).

- [x] Run a controlled project check in a plain-directory test workspace and wait for independent evidence that its subprocess is active before pressing Stop.
- [x] Report stopping until the core reports a terminal outcome. Confirm process exit, release of the workspace lease, and a durable cancellation/stopped result.
- [x] Exiting during an active turn requests cancellation first and restores the terminal. Interrupted/unknown-outcome display and no-replay on reopen are explicitly delegated to completed [ticket 04](04-resume-session-by-id.md) and its [resume/no-replay evidence](../04-resume-evidence.md), not claimed by the known-cancellation tests here.

## Answer

Ctrl-S now requests turn-only cancellation and retains the session, transcript and draft. Repeated/idle Stop is safe; focused review/reason entry is canceled without effect. The UI stays stopping until shared Turn returns. A deterministic production-entrypoint PTY fixture proves this while a real check has exited but its output still drains: the workspace lease remains held and no terminal receipt exists until release. Known completion records cancelled/stopped, releases the workspace lease, keeps the journal owned while staying open, and dispatches another turn only after fresh input.

Ctrl-D/C and actual SIGINT/SIGTERM are covered through the same controlled drain, with real process/lease cleanup and exact terminal restoration. Full regression, all TUI race tests repeated three times, boundary guards and vet pass. Previous uncommitted work and original red/green logs were preserved. [Evidence, commands and limits](../03-stop-evidence.md). No live inference/account action, private eval input, ATS/milestone change, or M9 acceptance claim.

## Comments

- Recovered and completed on 2026-11-28 in `/tmp/thras-m9-03`. Ticket 04 owns the separate interrupted-start/unknown/no-replay scenario; its [completed evidence](../04-resume-evidence.md) is linked rather than duplicated. Integration-tip reconciliation: latest `integration/m9-full-screen-tui` was `e161141439de4f5431c17b59a2c49f8bf01f2fb0`; `git merge integration/m9-full-screen-tui` reported already up to date and the ancestry check passed. The original integration worktree was not merged or modified. Final integration-wide spec/standards review is deferred to the coordinating agent, not represented as completed here.
- Integration follow-up: tickets 03 and 04 are merged separately with `--no-ff`; the pending ticket-04 pointer above now links completed evidence. Combined Stop/resume source review, focused TUI tests and boundary verification are recorded in [Merger03+04 evidence](../03-04-integration-evidence.md). This does not claim final M9 acceptance or integration-wide spec/standards signoff.
