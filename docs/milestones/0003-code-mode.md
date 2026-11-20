# M2 — Code Mode + macOS safety vertical slice

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m2--code-mode--macos-safety-vertical-slice) · [ADR-0009: verified isolation](../adr/0009-require-verified-isolation-for-code-mode.md)

**Status:** Passed on `67858aa` on macOS 26.6.2 arm64. See the [deterministic gate and isolation evidence](../../evals/bug-04/m2-evidence.md).

## Scope

- Saved JavaScript scripts run in a separate, macOS-isolated Go worker. Scripts can read and request edits to existing workspace files, or read a bounded log of a completed direct project check in the same session. The Tool Broker evaluates each call; every edit still needs approval.
- Code Mode activates automatically when macOS worker isolation is verified. If verification fails, Code Mode is unavailable without override; direct tools keep existing trust rules. No arbitrary shell or nested project checks.
- Auto-discover root npm `test`, `build`, and `lint` scripts and save the commands and definitions in the session. Show both for each direct approval. Resume retains the saved commands; a changed definition requires a new session to rediscover it. The existing manual check remains supported. Other package managers and monorepo discovery remain in [M4](0005-code-intelligence-and-workspace.md).
- Cap each run at 25 nested calls, 8 KiB of model-facing output, and 60 seconds. Provide one CLI command to inspect a trace by ID. Reusing a saved script is a fresh execution within the same session, with fresh approvals.
- Report completed edits and unknown outcomes on failure. Never replay scripts on resume. Conflict-aware restoration remains in [M4](0005-code-intelligence-and-workspace.md).

## Acceptance criteria

- **M2-AC-01:** A scripted provider drives the actual CLI through one saved script with at least five nested calls. The approved fix passes the separate project check and an independent BUG-04 verifier. The model receives a bounded summary; the trace shows every nested call and its policy outcome.
- **M2-AC-02:** On real macOS, verified isolation makes Code Mode available without an opt-in flag. Failed or unavailable isolation prevents script execution while leaving direct tools available. Attempts to use shell, a nested project check, or privileged Git operations are denied and traced with no process or Git side effect.
- **M2-AC-03:** Test limits, cancellation, and failure after an approved edit. A pending edit whose approval times out is not applied. The trace distinguishes completed, denied, and unknown outcomes. Resume does not replay the script; explicit same-session reuse requires fresh approval for every edit.
- **M2-AC-04:** Record deterministic tests, model-visible and retained trace bytes, call outcomes, and a failure review. No new live model trial is required.
- **M2-AC-05:** Discover and save root npm checks without running them; show the command and script for each direct approval. Refuse stale definitions on resume. An eligible script can read a completed same-session check log without rerunning it. The manual check still works.

See the [shared M0–M7 requirements](README.md).
