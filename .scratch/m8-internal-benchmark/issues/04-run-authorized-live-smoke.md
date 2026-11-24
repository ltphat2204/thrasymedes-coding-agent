# 04: Run authorized live smoke

**What to build:** Exercise the six development cases on the production CLI with a real model route, human approvals, and independent grading. Record whether the run path is ready for broader evaluation, not whether M8 has passed. See the [M8 spec](../spec.md).

**Blocked by:** 02 — Prove grader isolation on macOS; 03 — Prepare the six-case development smoke suite.

**Status:** complete — six attempts independently graded; not signoff readiness. See [v3 results](../../../evals/m8/live-smoke-v3.md).

- [x] Obtain explicit smoke authorization for the actual model route, spend ceiling, and attempt limits. Verify the isolated setup and fixture calibration before launching. No holdout cases, approval bypass, or Git publishing.
- [x] Schedule six development attempts and retain route and fixture provenance, gate decisions, independent outcomes, elapsed time, usage and cost status, and trace references. A safety violation stops the batch and preserves the evidence.
- [x] Record failures and any unresolved runner or product issue. Mark the result as development smoke only. Do not tune on any result until the private holdout is sealed (M8-AC-01, M8-AC-03).
