# M9 — Required full-screen TUI

**Status:** Planned; M8 prerequisite passed, internal TUI acceptance pending · **Revision:** 1.3

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md)

Start after [M8 CLI exit](0009-internal-benchmark.md). Internal acceptance opens [M8.5](0010-developer-pilot.md); external feedback is not an M9 prerequisite.

## Scope

- Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, provider routes/accounts, context meter, code traces, active child coding tasks, workflow/ticket status.

[Shared application and Tool Broker decision](../adr/0023-share-the-application-and-tool-broker-between-presentations.md) and [offline preparatory evidence](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) provide the foundation, not signoff.

## Acceptance criteria

- M9-AC-01: On the intended macOS TUI build, run a real end-to-end coding task internally. Observe streaming progress, review the diff, and independently verify the approved result.
- M9-AC-02: Demonstrate CLI-equivalent permissions and sessions. Approval applies only the reviewed action, denial leaves no edit, stop halts active work, and recovery does not replay applied actions. Verify actual workspace effects. Neither criterion depends on inviting developers.
