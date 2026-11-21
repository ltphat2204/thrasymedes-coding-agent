# M7 — Lightweight coding delegation B

**Revision:** 1.1 · **Status:** Scope approved; implementation and evidence pending

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b) · [ADR-0006](../adr/0006-stage-coding-delegation.md) · [Implementation spec](../../.scratch/m7-lightweight-delegation/spec.md)

## Scope

- Opt-in foreground delegation from `thras run --delegate`, inspectable with `thras delegate status SESSION_ID`. Reuse the agent loop for fresh, bounded child sessions: up to two concurrent readers or one exclusive writer. Retain parent/child lineage, cancellation, evidence, and provider usage/cost attribution. No automatic delegation in M6 workflows, detached jobs, or parallel writing.

## Acceptance criteria

- **M7-AC-01:** Explicit opt-in, fresh child context, concurrent read-only work, and bounded requests and results.
- **M7-AC-02:** Broker-enforced child scope on direct and nested tools; only named, individually approved, non-sensitive edits can be made by a writer child.
- **M7-AC-03:** Cross-process reader/writer exclusion for the checkout; child edits stay attributed to their owner and do not bypass Git gates.
- **M7-AC-04:** Cancellation, restart inspection, no replay of interrupted actions, and usage/cost attribution with explicit unknowns.
- **M7-AC-05:** Independent fresh review of a completed writer child's pinned evidence with separate advisory findings.
- **M7-AC-06:** Scripted production CLI evidence on real TypeScript repositories pinned to commits, independently verified with metrics and a failure review. Live model comparison belongs to M8.

See the [shared M0–M7 requirements](README.md).
