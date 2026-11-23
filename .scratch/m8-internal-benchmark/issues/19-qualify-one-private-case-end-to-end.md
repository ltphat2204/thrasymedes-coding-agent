# 19: Qualify one private case end to end

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Demonstrate one reusable offline fixture-qualification path from private custody through the Standard runner to independently graded receipts on both pinned builds. Recover the existing candidate only if its exact inputs can be verified; otherwise replace it prospectively.

**Blocked by:** None (can start immediately).

**Status:** complete — private qualification path verified; the case is development-only

- [x] An independent reviewer verifies a reproducible private calibration receipt bound to exact input and oracle digests: the broken start and a plausible wrong outcome are rejected; the reference outcome is accepted.
- [x] Before private CLI execution, verify content-free denial on the actual evaluator and reference paths from the CLI and an approved project process as the Standard runner. Keep private evaluator material out of the runner workspace; use a scoped Terminal handoff only if needed for runner access.
- [x] Execute the same task offline on the pinned M7 and M8 builds with materially comparable access, equivalent budgets and approval rules, and no hidden grading feedback. Retain both independently graded receipts with exact input/profile/build digests, applicable discovery and approvals, and trace references.
- [x] Report only aggregate readiness and opaque evidence references. Scripted qualification is access evidence, not independent model diagnosis or permission to freeze, draw, or run live.

## Comments

The first handoff verified actual-path denial on both pinned builds (`terminal.5oWJZ5p0`), but the launcher rejected nested output paths before either task reached the CLI. The empty intake was missing evidence, not an oracle rejection.

The corrected [qualification handoff](../../../evals/m8/private-case-qualification.md) uses fresh direct-child output paths and stops before grading if the intake is incomplete. The operator reported all seven inert checks passed under the Standard runner. A separately authorized one-shot recovery used fresh challenge-bound isolation proofs and a separate authorization. Preserve both records; do not rerun either handoff.

The operator completed the one-shot handoff (`terminal.Ajed96fl`). The approval diff was pasted into the coordinator conversation, exposing solution-bearing material outside private evaluation custody. Treat this case as development-only; do not include it in a prospective holdout. Qualification receipts still establish the scripted access path.

## Answer

Both pinned builds passed independent grading (2/2). Independent reviewers verified the calibrated inputs, build and profile bindings, fresh challenge and actual-path denials, one durable approved edit per arm, loopback-only execution, and grading outside the runner with no feedback. The original failed run and recovery records remain separate. Comparison receipt SHA-256: `7874f794356f2e435580caf8b0c1091e53c897ca5573556eae75ad258917ea5a` (opaque evidence: `terminal.Ajed96fl`). This closes Ticket 19 only. It does not close Ticket 15, qualify a holdout candidate, or authorize a freeze, draw, or live run.
