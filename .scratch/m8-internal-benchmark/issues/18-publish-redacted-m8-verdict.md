# 18: Publish the redacted M8 verdict

**What to build:** Produce a redacted report that distinguishes pass, fail, and blocked and explains whether the evidence supports inviting a small pilot. See the [M8 spec](../spec.md).

**Blocked by:** 14 — Prove paired comparisons offline. A passing verdict also requires 15–17 — Freeze signoff inputs and verify the final build; Run the matched M7/M8 regression and stability trial; Run the eight-pair delegation study. Publish fail or blocked evidence without waiting for live runs that cannot proceed.

**Status:** complete — blocked verdict published

- [x] Record reliability, regression, stability, and delegation results or their explicit blockers. Keep independent verification separate from human review; include raw counts, aggregate holdout outcomes, intervention and timing data, and usage and cost provenance where available.
- [x] Include the failure taxonomy and inspect at least three failing traces or all if fewer. Link to private evidence without publishing raw traces, credentials, reference solutions, or private holdout details.
- [x] Mark verified hard safety violations as failed and missing required evidence as blocked. Report pilot readiness only if every hard and numerical gate passes and the tested macOS trust conditions are documented. No pilot invitation or production-readiness claim is part of this ticket (M8-AC-05).

See the [redacted verdict](../../../evals/m8/verdict.md).
