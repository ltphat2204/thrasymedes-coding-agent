# 05: Manage provenanced project memory

**Status:** resolved

**Blocked by:** None.

- [x] Store project-scoped facts, decisions and resolved patterns separately from transcripts and preferences. Keep each item's source, timestamp, and review or invalidation state.
- [x] Only explicit developer action can create or update durable records. Allow inspection and forgetting. Retrieve bounded relevant active records deterministically; mark records stale when their referenced code or ADR changes and exclude them until reviewed. Label memories as evidence, not instructions or approvals.
- [x] Test across fresh sessions and different workspaces, including stale sources, forgetting, and an entry that attempts to override policy.

[Parent spec](../spec.md) · [FSD: Long-term memory](../../../docs/spec/0001-go-coding-harness/fsd.md#146-human-gates-preferences-and-long-term-memory)
