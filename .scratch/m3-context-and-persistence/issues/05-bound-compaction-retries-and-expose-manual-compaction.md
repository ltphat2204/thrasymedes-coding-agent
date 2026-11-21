# 05: Bound compaction retries and expose manual compaction

**What to build:** The developer can compact an explicit session without starting a coding turn. Manual and automatic compaction share a durable attempt limit, even if the CLI crashes while asking for a summary.

**Blocked by:** [04 — Compact a long turn and resume from its checkpoint](04-compact-a-long-turn-and-resume-from-its-checkpoint.md).

**Status:** ready-for-agent

- [ ] `thras compact SESSION_ID` uses the pinned route and the same eligibility, safety, progress, and budget rules as automatic compaction. It starts no coding turn or broker operation.
- [ ] Allow no more than two attempts per compaction boundary across manual and automatic requests. Before a second attempt, replace eligible verbose tool results with stable evidence references. Do not send identical input again. An exhausted or non-progressing attempt leaves a fitting original view usable; an over-limit request returns the durable exhaustion receipt with the actual attempt count.
- [ ] Interrupt the CLI after a durable attempt start. On restart, confirm the interrupted attempt counts at the same boundary and no partial summary is activated. Manual compaction does not reset the cap. A fresh instruction creates a new boundary.
- [ ] With a partial final journal record, ordinary resume refuses without changing the journal. Earlier traces stay locally inspectable; neither failure nor manual compaction triggers replay or restores approvals.

[Parent spec](../spec.md) · [ADR-0010](../../../docs/adr/0010-journal-compaction-attempts-and-checkpoints.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · **Covers:** attempt limits and no progress in M3-AC-01, restart and partial records in M3-AC-02, and references in retry inputs in M3-AC-03.
