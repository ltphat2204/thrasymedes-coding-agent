# M9 — Required full-screen TUI

**Status:** Planned; M8 prerequisite passed, internal TUI acceptance pending · **Revision:** 1.4

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md)

Start after [M8 CLI exit](0009-internal-benchmark.md). Internal acceptance opens [M8.5](0010-developer-pilot.md); external feedback is not an M9 prerequisite.

## Scope

- Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, provider routes/accounts, context meter, code traces, active child coding tasks, workflow/ticket status.

[Shared application and Tool Broker decision](../adr/0023-share-the-application-and-tool-broker-between-presentations.md) and [offline preparatory evidence](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) provide the foundation, not signoff. The [final shared-core record](../../.scratch/clean-architecture/verification.md) pins candidate `9d30b5f`: inward lifecycle/workflow/delegation and direct/nested broker orchestration, full-source guards including app/platform files, independent-port callers, 261 full-suite passes, 15 race-enabled gates and explicit deadline passes. It separately records legacy-prefix compatibility, active-check cancellation, exact consent/denial, unknown/no-replay and the unprovisioned TS-01 gate. Maintainer final code review is pending. These results are preparation only; both TUI criteria below remain pending and no pilot invitation is authorized.

## Acceptance criteria

- M9-AC-01: On the intended macOS TUI build, run a real end-to-end coding task internally. Observe streaming progress, review the diff, and independently verify the approved result.
- M9-AC-02: Demonstrate CLI-equivalent permissions and sessions. Approval applies only the reviewed action, denial leaves no edit, stop halts active work, and recovery does not replay applied actions. Verify actual workspace effects. Neither criterion depends on inviting developers.
