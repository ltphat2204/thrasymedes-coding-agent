# Verify the TUI before the developer pilot

**Status:** Accepted.

Deliver in the order **M8 → M9 → M8.5** without renumbering the milestones. Closing the diagnostic report does not clear M8: the three public cases and required safety controls must be verified on one pinned macOS CLI candidate, under declared profiles, before M9. M9 builds and internally verifies the full-screen TUI on the shared application and broker, including a real end-to-end task and parity with CLI permissions, approvals, stop and recovery. Do not make M9 wait for developer feedback. M8.5 invites consenting developers only after those gates pass, with TUI as the primary interface and CLI available for support.

This changes delivery order, not runtime architecture, the two evaluation levels, the three-case M8 scope or the safety bar. Reuse compatible evidence and separately authorize any missing live attempts; historical results stay attached to their tested builds.

See [M8](../milestones/0009-internal-benchmark.md), [M9](../milestones/0011-full-screen-tui.md), [M8.5](../milestones/0010-developer-pilot.md), and [ATS §21.6](../spec/0001-go-coding-harness/ats.md#216-level-1-exit-gate--complete-m8-before-tui).
