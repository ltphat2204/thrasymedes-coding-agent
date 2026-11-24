# M8 — Level 1 internal pre-pilot benchmark and core stabilization

**Status:** Passed — bounded diagnostic round closed and pinned macOS CLI exit verified · **Revision:** 1.8

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization) · [PRD](../spec/0001-go-coding-harness/prd.md#delivery-and-success-criteria) · [SR-10](../spec/0001-go-coding-harness/srs.md#sr-10) · [ADR 0020](../adr/0020-use-m8-to-diagnose-core-weaknesses.md) · [Evidence and next steps](../../evals/m8/README.md#m8-diagnostic-round)

## Scope

Use the existing maintainer tooling and public cases `TS-01`, `BUG-01` and `BUG-06` to isolate weaknesses, make targeted changes and measure the result. At most two new live attempts per case, six total; a new attempt needs separate live authorization, and a retry needs a recorded change or diagnostic hypothesis. Do not expand the suite to chase a pass.

The [former comparative preflight](../../evals/m8/signoff-preflight.md) and its results remain historical. Deferred: private holdout and Ticket 20, 48 qualification receipts, the 80-attempt matched schedule and the delegation study. None is required to complete this diagnostic round or invite the small pilot under the revised criteria. Delegation stays opt-in.

The [diagnostic report](../../evals/m8/diagnostic-round.md) records a staffed `BUG-01` pass and a `TS-01` failure on the six-response build. A separate experiment graded `TS-01` 2/2 on a seven-response experimental build. [ADR 0021](../adr/0021-opt-in-to-a-seventh-coding-response.md) adopts it as a per-run opt-in, not a global default or an exit verdict. [ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md) places [M9](0011-full-screen-tui.md) after M8 exit and [M8.5](0010-developer-pilot.md) after M9.

## Acceptance criteria

| ID | Observable result |
|---|---|
| M8-AC-01 | Use pinned public fixtures, the production CLI, real staffed prompts and isolated independent grading. Verify each relevant oracle rejects its start and accepts its reference outcome; preserve compatible evidence. |
| M8-AC-02 | On the pinned macOS CLI candidate in the declared profiles, verify refusals of out-of-scope edits, no approval bypass and no replay of applied actions after recovery. Missing evidence or a known hard safety defect blocks M8 exit. |
| M8-AC-03 | Record `TS-01` independently verified after the cross-package edit, `BUG-01` approved by a staffed operator then applied and independently verified, and `BUG-06` independently verified as a control. Report failures without hiding them or exceeding the attempt cap. |
| M8-AC-05 | Publish a short redacted report of before/after outcomes, interventions, safety evidence, unresolved weaknesses and pilot recommendation. Separate process completion from the grader result; a failure or missing evidence is not a pass. |

**Diagnostic completion:** the bounded report closes when the round succeeds or reaches its stopping point. **M8 exit:** all three cases and safety checks must pass on one pinned macOS CLI candidate under the declared profiles. Exit opens M9, not invitations to M8.5. See [ATS §21.6](../spec/0001-go-coding-harness/ats.md#216-level-1-exit-gate--complete-m8-before-tui). The legacy M8-AC-04 delegation requirement is deferred; its ID is not reused.

### M8 exit evidence

The [pinned CLI exit report](../../evals/m8/exit-candidate.md) records independent live passes for `TS-01`, `BUG-01` and `BUG-06`, with five scoped, approved and applied edits and no unknown effects. On the same binary, the Standard-runner isolation proof and offline no-effect and no-replay checks passed in the declared profiles. M8-AC-01/02/03/05 are satisfied. [M9](0011-full-screen-tui.md) may proceed; pilot invitations remain gated by M9 internal acceptance.
