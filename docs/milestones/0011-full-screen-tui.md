# M9 — Required full-screen TUI

**Status:** Planned; M8 prerequisite passed, internal TUI acceptance pending · **Revision:** 1.6

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [Working spec](../../.scratch/m9-full-screen-tui/spec.md) · [ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md) · [ADR 0024](../adr/0024-scope-session-auto-write-to-direct-edits.md)

Start after [M8 CLI exit](0009-internal-benchmark.md). Internal acceptance opens [M8.5](0010-developer-pilot.md); external feedback is not an M9 prerequisite.

## Scope

- Transcript-first Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, Stop, and session navigation. Local slash commands open provider, context, trace, child session, and workflow/ticket views and invoke the existing ChatGPT login/logout flows.
- Shared, explicit session auto-write opt-in for direct main-agent edits only. Keep per-edit approval as the default and leave command and Git gates in force.

[Shared application and Tool Broker decision](../adr/0023-share-the-application-and-tool-broker-between-presentations.md) and [offline preparatory evidence](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) provide the foundation, not signoff. The [final shared-core record](../../.scratch/clean-architecture/verification.md) pins candidate `9d30b5f`: inward lifecycle/workflow/delegation and direct/nested broker orchestration, full-source guards including app/platform files, independent-port callers, 261 full-suite passes, 15 race-enabled gates and explicit deadline passes. It separately records legacy-prefix compatibility, active-check cancellation, exact consent/denial, unknown/no-replay and the unprovisioned TS-01 gate. Maintainer final code review is pending. These results are preparation only; both TUI criteria below remain pending and no pilot invitation is authorized.

### Offline implementation progress

[Ticket 02 evidence](../../.scratch/m9-full-screen-tui/02-stream-review-evidence.md) demonstrates production `thras tui` streaming and exact review/approve/deny through deterministic macOS PTYs, including backpressure, focus/reasons, stale/canceled refusals, resize, safe output and exit cleanup. The shared Open/Turn/Close and Tool Broker remain authoritative; optional reasons are explicitly local-only. This is offline preparatory evidence, not a change to either acceptance criterion below. Stop-and-stay, resume, auto-write and remaining views are still later tickets; no live acceptance or pilot is authorized.

## Acceptance criteria

- M9-AC-01: On the intended macOS TUI build, run a real end-to-end coding task internally. Observe streaming progress, review the diff, and independently verify the approved result.
- M9-AC-02: Demonstrate CLI-equivalent permissions and sessions. In default mode, approval applies only the reviewed action and denying an edit leaves no edit. In auto-write mode, only eligible edits skip per-edit approval; denied commands do not run, protected actions keep their existing gates, and resume does not inherit the opt-in. Stop halts active work and recovery does not replay applied actions. Verify actual workspace and process effects. Neither criterion depends on inviting developers.
