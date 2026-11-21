# 06: Prove the M3 exit gate with BUG-04

**What to build:** Demonstrate on a pinned coding task that the real CLI compacts a long turn, survives a crash after an approved edit, and finishes after a fresh instruction without repeating a side effect. Record reproducible evidence for M3 signoff.

**Blocked by:** [03 — Save and start from a handoff](03-save-and-start-from-a-handoff.md) and [05 — Bound compaction retries and expose manual compaction](05-bound-compaction-retries-and-expose-manual-compaction.md).

**Status:** ready-for-agent

- [ ] A scripted provider drives the real CLI from the pinned BUG-04 baseline through enough history to force compaction within one turn. Verify progress, retained instructions and recent exchanges, intact call/result groups, and access to retained evidence without rewriting the original history.
- [ ] Kill the CLI after the approved edit lands but before writing its result. Verify the edit on disk and the durable start with no result. Demonstrate the actual interruption, not just a fabricated journal or a sleep intended to hit the write gap.
- [ ] Resume the same session first without input. It reports the unknown tool outcome and makes no inference or side effects. Then give a fresh instruction, verify the checkpoint is restored and the edit and its approval are not replayed, and pass the existing independent BUG-04 verifier outside the agent workspace.
- [ ] Run the deterministic suite on the integrated revision. Record all five M3 acceptance results, fixture and environment metadata, context sizes, estimated and reported usage where available, compaction attempts and outcomes, verifier result, and a failure review. Leave any unproven criterion open. No new live trial is required.

[Parent spec](../spec.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · [BUG-04 fixture](../../../evals/bug-04/README.md) · **Covers:** real crash fixture in M3-AC-02 and signoff evidence in M3-AC-05.
