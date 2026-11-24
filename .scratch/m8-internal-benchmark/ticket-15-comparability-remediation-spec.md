# Ticket 15 — TS-04 grading and matched-regression remediation

**Status:** ready-for-agent · **Version:** 1.0 · **Scope:** offline remediation only; signoff remains blocked.

[Ticket 15](issues/15-freeze-signoff-inputs-and-verify-final-build.md) · [M8 working spec](spec.md) · [24-case audit](../../evals/m8/signoff-comparability.md) · [Bounded discovery decision](../../docs/adr/0016-limit-brokered-directory-discovery.md) · [Comparability decision](../../docs/adr/0017-preserve-m8-signoff-comparability.md) · [ATS §21.5](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation)

## Problem Statement

TS-04's evaluator can reject an otherwise correct, approved alias repair because the agent inspected the workspace first. Fixing that grading defect will not resolve the separate access issue: published M7 lacks the parent-session directory discovery shipped by M8. The offline audit established a shared task-relevant route for 19 public fixture inputs; BUG-04 and TS-02–05 still lack an established match. Counting a scripted known-path read as discovery or supplying answer-bearing paths would invalidate the matched regression.

## Solution

Correct TS-04's grading rule without changing either build or the Tool Broker. Separately check whether ordinary metadata already present in the pinned public fixtures gives both builds a neutral starting point on each blocked case. Record the route and evidence where it works, or record what is missing and keep signoff blocked. Treat shipped discovery differences as useful observations, not matched results or authorization to run a separate live study.

## User Stories

1. As a developer, I want to read relevant files before proposing the alias repair, so that normal investigation does not fail a correct task attempt.
2. As a developer, I want the edit still gated by the existing approval, so that a grader change does not widen permissions.
3. As an evaluator, I want install attempts and unrelated changes rejected even if the resulting alias resolves, so that a correct final state cannot hide a disallowed action.
4. As an evaluator, I want the compiler and patch-scope checks unchanged, so that the permitted investigation does not replace independent grading.
5. As a maintainer, I want the same public inputs and workspace and approval rules in both arms, so that I can interpret a matched regression.
6. As a maintainer, I want to distinguish file readability from file discoverability, so that a scripted tool call does not disguise an access mismatch.
7. As a maintainer, I want ordinary project metadata tried before any fixture redesign, so that a shared starting point does not require artificial hints.
8. As a harness user, I want bounded discovery to remain available in M8, so that the product can find relevant files without requiring a shell or weakening workspace protections.
9. As a holdout custodian, I want the signoff inputs and locked holdout left untouched while the match remains unresolved, so that this remediation cannot compromise their provenance.
10. As a release decision maker, I want unresolved cases explicitly listed and retained in the denominator, so that a partial match is never reported as readiness.

## Implementation Decisions

- **Evaluator defect.** TS-04 permits direct `read_file` and, when advertised, `list_directory` before the approved edit. Preserve the allowed edit count and file/scope checks, the no-install rule, the compiler oracle, durable approval evidence, and existing verdicts for missing or invalid evidence. A disallowed install/execution request cannot be excused by the final patch; a refused request is not a successful install.
- **Pinned builds.** Do not change published M7, add or suppress tools in M8, change the Git-backed or plain workspace profile to obtain a match, or grant additional approvals. Use the original public task prompts and the same workspace and approval rules for both arms.
- **Metadata first.** For each of BUG-04 and TS-02–05, start from what the task tells the agent and ordinary project metadata already present in the pinned fixture. Follow references to the information and actions the task requires. Read paths known only to the evaluator can demonstrate that a file is readable, not that a shared route reaches it. Do not add a selected file inventory, provide the correct alias target, list hidden references, or otherwise remove diagnosis or search the case is meant to test.
- **Disposition.** Record the starting point, material tool access, and outcome for each of the five rows. If an existing neutral route reaches the needed evidence without reducing coverage, retain the proof for final-input rechecks. If no such route is established, record the missing step. Continue to require all 24; do not replace or drop a row to reach the threshold. Do not freeze final inputs or the schedule, inspect or redraw the assignment, or start live signoff in this slice.

## Testing Decisions

- **TS-04 evaluator seam:** use the existing offline TypeScript runner through the production CLI and scripted loopback provider, observing its public attempt verdict, durable approval record, and independently graded diff. A valid inspection followed by the correct approved patch passes. Negative cases show that an attempted install/disallowed action, an unapproved edit, or an out-of-scope change cannot become a passing attempt. Use an inert scripted request or captured journal evidence for disallowed execution; do not run an install to test the grading rule. Keep the existing baseline/reference calibration and TS slice checks.
- **Comparability seam:** use the same production CLI/loopback boundary on the pinned M7 and M8 builds with the public fixtures. Capture model-facing results for the metadata and operations used, and document where a path was supplied by the probe rather than reached via the task. Existing 24-case audit evidence is prior art, not a substitute for evidence when a route is claimed to have changed. Do not infer model quality or signoff readiness from scripted passes.

## Out of Scope

Harness tool or policy changes; new product features; fixture redesign or coverage cuts to manufacture parity; freezing a suite or schedule; changing how the matched-regression threshold works; opening or resealing the locked holdout; live inference; final runner-isolation or trace signoff; and a pilot invitation.

## Further Notes

The implementation may close the TS-04 grading defect without unblocking TS-04's comparison. The existing audit and readiness record must continue to show that distinction. This spec is ready for offline implementation review; it does not authorize a live run or change milestone acceptance criteria.
