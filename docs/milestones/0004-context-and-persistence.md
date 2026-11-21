# M3 — Context, compaction and persistence

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m3--context-compaction-and-persistence) · [PR-04](../spec/0001-go-coding-harness/prd.md#product-requirements) · [ADR-0010](../adr/0010-journal-compaction-attempts-and-checkpoints.md)

## Scope

- Model-specific context budgets, bounded compaction within and between turns, historical evidence lookup, safe resume, explicit handoffs, and actionable error receipts.
- Automatic ticket scheduling and process reattachment are out of scope.

## Acceptance criteria

- **M3-AC-01:** Enforce configured limits by exact model route, or label and enforce a 64 KiB local ceiling. Local context inspection makes no provider call. If compaction fails but the request fits, continue. Local exhaustion or an explicit provider context rejection returns an actionable `CONTEXT_BUDGET_EXHAUSTED` receipt without retrying a rejected request.
- **M3-AC-02:** A scripted [BUG-04](../../evals/bug-04/README.md) CLI fixture compacts within one turn, retains all user messages, the recent tail and the original history, and survives a crash after the approved edit lands but before writing its result. Resume restores the last valid view, reports the unknown outcome, and waits for a fresh instruction. Nothing is replayed and the existing independent verifier passes. At the same boundary, the manual and automatic two-attempt cap survives a crash and no partial summary becomes active. For a partial final record, refuse resume without altering the journal and keep earlier traces inspectable.
- **M3-AC-03:** Stable references replace eligible old output in the model's view. Same-session lookup pages through retained evidence at no more than 4 KiB per encoded result, rejects foreign references, and runs no action.
- **M3-AC-04:** After a completed turn, the developer can save and inspect a handoff with their decisions and next work, then start a fresh session in the same workspace on the source route. The handoff is an immutable journal record. Import treats verification as historical and carries neither the conversation nor approvals.
- **M3-AC-05:** Capture deterministic results, context sizes, compaction attempts, and a failure review. A new live model trial is not required.

See the [shared M0–M7 requirements](README.md). No M3 acceptance evidence has been recorded yet.
