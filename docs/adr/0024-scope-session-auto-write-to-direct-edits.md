# Scope session auto-write to direct edits

**Status:** Accepted design for M9; implementation and internal acceptance pending.

Keep per-edit approval as the default. At the start of a fresh session, either CLI or TUI may let the developer explicitly authorize the main agent's otherwise-allowed direct file edits in the granted workspace without individual prompts. Put this decision in the [shared Tool Broker](0023-share-the-application-and-tool-broker-between-presentations.md), not in a presentation that answers approval prompts on the developer's behalf. This reduces prompt fatigue without making the interface a source of permissions. The opt-in is not an inherited permission on resume.

The exception does not apply to nested Code Mode or child-session edits, restore operations, project checks, or Git proposals. It grants no shell access and does not weaken file validation, staleness checks, writer leases, or [review-bound Git approval](0005-gate-git-actions-on-reviewed-proposals.md). Distinguish the session authorization from individual human approval in evidence. An authorized edit still requires a recorded start and completion to count toward an agent-only change or workspace checkpoint under [ADR 0011](0011-attribute-workspace-changes-to-completed-edits.md); missing outcomes remain unknown and are not replayed.

[M9 milestone](../milestones/0011-full-screen-tui.md) · [Planned behavior](../spec/0001-go-coding-harness/fsd.md#73-m9-session-auto-write) · [M9 acceptance](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [Working spec](../../.scratch/m9-full-screen-tui/spec.md)
