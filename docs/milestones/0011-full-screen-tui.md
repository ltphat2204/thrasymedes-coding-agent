# M9 — Required full-screen TUI

**Status:** Administratively closed for `v0.1.0-alpha.1` by maintainer-requested WAIVER / deferred live gate; live acceptance not demonstrated · **Revision:** 1.9

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [Working spec](../../.scratch/m9-full-screen-tui/spec.md) · [ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md) · [ADR 0024](../adr/0024-scope-session-auto-write-to-direct-edits.md)

Start after [M8 CLI exit](0009-internal-benchmark.md). Actual internal acceptance—not administrative closure—opens [M8.5](0010-developer-pilot.md); external feedback is not an M9 prerequisite.

## Planned post-alpha startup follow-up

[M9.1 — TUI startup and saved default routes](0013-tui-startup-and-saved-default-routes.md) separately plans bare-command entry, pre-session connection setup and explicit default persistence under [ADR 0025](../adr/0025-separate-tui-setup-defaults-from-session-authority.md). Its [working specification](../../.scratch/tui-startup-onboarding/spec.md) is ready-for-agent, not implemented. Acceptance is in [ATS M9.1](../spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes). This follow-up does not reopen the resolved alpha tickets, claim their deferred live criteria passed or alter the waiver below.

## Administrative closure and release exception

The user explicitly requested closing the remaining tickets, delivering main, a tool-focused README and an alpha release. Tickets [11](../../.scratch/m9-full-screen-tui/issues/11-preflight-pinned-macos-build-offline.md) and [12](../../.scratch/m9-full-screen-tui/issues/12-verify-internal-tui-acceptance.md) are resolved by **WAIVER / deferred live gate**, not test completion. M9 is administratively closed for release with validation debt; it has **not passed live acceptance**.

**M9-AC-01 and M9-AC-02 remain unpassed/pending validation.** The criteria below remain the validation target. Missing live-profile/isolation confirmation and separate live authorization were not supplied. Offline evidence and historical blocked preflight are retained, not upgraded to live success or readiness. The release exception does not authorize inference, account activity or a pilot invitation. Future acceptance must pin/revalidate the intended executable/profile, confirm isolation and obtain separate bounded authorization; a later release binary is not automatically the historical candidate. [Current handoff](../../.scratch/m9-full-screen-tui/12-acceptance-handoff.md). No architecture or runtime permission change is made.

## Scope

- Transcript-first Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, Stop, and session navigation. Local slash commands open provider, context, trace, child session, and workflow/ticket views and invoke the existing ChatGPT login/logout flows.
- Shared, explicit session auto-write opt-in for direct main-agent edits only. Keep per-edit approval as the default and leave command and Git gates in force.

[Shared application and Tool Broker decision](../adr/0023-share-the-application-and-tool-broker-between-presentations.md) and [offline preparatory evidence](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) provide the foundation, not signoff. The [final shared-core record](../../.scratch/clean-architecture/verification.md) pins candidate `9d30b5f`: inward lifecycle/workflow/delegation and direct/nested broker orchestration, full-source guards including app/platform files, independent-port callers, 261 full-suite passes, 15 race-enabled gates and explicit deadline passes. It separately records legacy-prefix compatibility, active-check cancellation, exact consent/denial, unknown/no-replay and the unprovisioned TS-01 gate. Maintainer final code review is pending. These results are preparation only; both TUI criteria below remain pending and no pilot invitation is authorized.

### Offline implementation progress

[Ticket 02 evidence](../../.scratch/m9-full-screen-tui/02-stream-review-evidence.md) demonstrates production `thras tui` streaming and exact review/approve/deny through deterministic macOS PTYs, including backpressure, focus/reasons, stale/canceled refusals, resize, safe output and exit cleanup. The shared Open/Turn/Close and Tool Broker remain authoritative; optional reasons are explicitly local-only. This historical offline preparatory evidence does not change either acceptance criterion below. Tickets 03–10 and the [review fixes](../../.scratch/m9-full-screen-tui/review-fixes-evidence.md) now cover Stop, resume, auto-write and remaining views; their temporary test executables are not evidence for a retained candidate.

[Ticket 11 offline preflight](../../.scratch/m9-full-screen-tui/11-preflight-evidence.md) pins production source `2683829b83a81de39d1ba652017bdb674a6cbe9a` and Darwin/arm64 executable SHA-256 `6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269`, reproducible across two source paths. The same executable passed 25 deterministic production CLI/TUI safety/rehearsal tests without skips, including real active Stop/process/lease cleanup, exact approval/denial, unknown/no-replay, auto-write/protected gates and independent HEAD/index checks. Public BUG-04 v1 rehearsal and separate oracle calibration passed; retained artifacts are external to Git. **Historical preflight was blocked**, not ready: intended live operator/provider/model/limits and enforceable runner/grader isolation were unconfirmed and remain validation debt. Tickets 11/12 are now administratively resolved by the waiver above; the preflight is not retrospectively ready. This is not M9-AC-01 or final M9-AC-02 acceptance, live authorization, or a pilot opening.

## Acceptance criteria

- M9-AC-01: On the intended macOS TUI build, run a real end-to-end coding task internally. Observe streaming progress, review the diff, and independently verify the approved result.
- M9-AC-02: Demonstrate CLI-equivalent permissions and sessions. In default mode, approval applies only the reviewed action and denying an edit leaves no edit. In auto-write mode, only eligible edits skip per-edit approval; denied commands do not run, protected actions keep their existing gates, and resume does not inherit the opt-in. Stop halts active work and recovery does not replay applied actions. Verify actual workspace and process effects. Neither criterion depends on inviting developers.
