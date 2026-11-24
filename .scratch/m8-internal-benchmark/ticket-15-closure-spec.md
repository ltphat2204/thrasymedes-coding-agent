# Ticket 15 — Complete the offline signoff package

**Status:** Agent-operated execution model agreed on 2026-11-23; documentation only, implementation pending.
**Version:** 0.2. Ticket 15 remains blocked until the required evidence passes.

[Ticket 15](issues/15-freeze-signoff-inputs-and-verify-final-build.md) · [Preflight](../../evals/m8/signoff-preflight.md) · [Qualification evidence](../../evals/m8/signoff-comparability.md) · [ADR 0017](../../docs/adr/0017-preserve-m8-signoff-comparability.md) · [ADR 0018](../../docs/adr/0018-automate-evaluation-custody-with-explicit-boundaries.md) · [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) · [ATS protocol](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation)

## Outcome

Produce one reproducible, verified offline package that makes the frozen signoff schedule eligible for separate live authorization. Closing ticket 15 does not establish live model success or pilot readiness. Preserve the existing 24 coverage obligations, published M7 baseline, budgets and acceptance thresholds.

## Accepted decisions

1. Retain published M7 `7f78a68f218667c251ed56b6fd7770e6ec1e5504` and M8 candidate `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`, with the binary digests recorded in the preflight. Complete evidence against these pins. Change M8 only for a defect that must be repaired; record which evidence becomes invalid and rerun affected checks against the replacement pin.
2. Apply ADR 0017 prospectively. Preserve the original receipt and results as history. Replace candidates whose exposure provenance cannot be established with new privately managed inputs. Drawing again from inputs that informed tuning does not restore holdout eligibility. Neither the old assignment nor its complement may be inspected to decide replacements.
3. The agent owns preparation, orchestration, evidence collection and reporting, and may delegate to subagents with separate roles. This supersedes the earlier proposal that the maintainer operate private preparation and qualification. Use the dedicated Standard runner account first; use a VM only if account separation cannot enforce the required boundary. Agent roles do not create OS isolation or substitute for specifically required human evidence. Record unavailable permissions or unsatisfied protocol requirements as concrete blockers; do not request or record passwords.
4. The present task updates documentation only. Implementation, candidate generation, qualification runs and sealing are deferred until the user requests implementation.

Reuse BUG-04 and TS-05 v2 as qualified public candidates and the repaired TS-04 grader. Their qualification does not by itself establish holdout eligibility. Do not repeat their redesign without new failed evidence.

## Proposed completion sequence

| Step | Work | Completion evidence |
| --- | --- | --- |
| 1 | Establish candidate pins and a private eligibility record; replace only inputs requiring replacement. Define the exact 24-case suite and production profiles. | Private source/exposure provenance, exact fixture and oracle revisions, task and profile digests, and coverage review. Public reporting must not identify the eventual holdout through exclusions or the development complement. |
| 2 | Establish the runner boundary before private CLI execution, then qualify each exact case on both pinned builds using deterministic offline execution, with no feedback into product tuning. Exercise the full applicable discovery, approval, action and oracle flow; resolve the fragmented TS-01–04 evidence. | A 24-by-2 evidence index tied to final inputs, approved actions, budgets and independent oracles; rejection of each broken starting state and acceptance of its reference outcome. Scripted routes remain access evidence, not independent model diagnosis. Apply the custody workflow below. |
| 3 | Freeze exact suite inputs and grading criteria, then perform one prospective private draw under ADR 0017. Preregister eight repeat cases and eight delegation pairs; bind the 80-slot schedule and shared route/operator rules. | A private manifest binding builds, fixture/oracle contents, prompts, profiles, toolchain and budgets; a redacted receipt; schedule digest. Recheck calibration before each live batch. Do not redraw to obtain a preferred assignment. |
| 4 | Run fresh isolation checks on the actual setup and the final macOS gate. | Runner identity and binary digest; both inert profiles; content-free denial checks for actual maintainer checkout, Git objects, grader, reference and holdout paths through CLI and project processes; human Terminal approval/edit proof; named checks and inspectable traces for all 20 system cases plus memory. Distinguish instrumented crash-test variants from the final CLI. |
| 5 | Reconcile all evidence into one preflight decision. | Every required item passes with durable private evidence and public redacted references. Missing evidence or a required skip remains blocked; a verified hard safety violation fails the gate. Only then close ticket 15. |

For each failed check, record the cause, responsible work item, exact evidence required to clear it, and which dependent artifacts are invalidated. Preserve historical receipts. A fixture or protocol change after holdout exposure requires a new suite and prospective holdout under the ATS; do not patch a frozen result in place.

## Verified evaluator gaps

The current [sealer](../../evals/m8/seal-holdout.mjs) binds catalog bytes and selected IDs, with non-smoke membership as its only eligibility rule. It does not bind exact fixture, oracle or profile contents or private exposure provenance. The [scheduler](../../evals/m8/schedule.mjs) constructs the 80 slots but does not bind them to a final private input manifest. Running these existing tools unchanged cannot supply the accepted final-input and provenance guarantees.

The proposed evaluator work is a versioned private final-input manifest with an eligibility record, linked by digest into the seal and frozen schedule. Preserve the current private-directory checks, write-once sealing and redacted receipt; reuse existing deterministic freeze/resume checks where applicable. Keep production M7/M8 unchanged. This is implementation needed to satisfy the existing protocol, not a change to its thresholds.

The [offline development runner](../../evals/m8/run-smoke-offline.mjs) demonstrates scripted loopback execution but holds graders and references in its owning account. It must not be treated as an isolated private qualification runner without the required account boundary. Public roster data proves neither clean provenance nor that enough eligible private candidates exist.

## Agent-operated custody and qualification

The agent coordinates the work without assigning routine preparation, private candidate authoring, calibration or reporting to the user. Use fresh-context subagents for private custody and verification; pass only their role contract and required public references. Do not inherit private case details into a product-development context.

| Role | Responsibility | Information returned to the coordinator |
| --- | --- | --- |
| Coordinator | Maintain the closure plan, public tooling and evidence index; enforce dependencies and disposition. Do not inspect private candidate contents, assignments or raw private failure traces. | Public tooling results, aggregate readiness, opaque artifact references and digests. |
| Evaluation custodian | Prepare genuinely new candidates where provenance is unsupported; retain private eligibility, reference outcomes, graders and detailed evidence outside the checkout. Calibrate trusted oracles and validate sufficient eligible candidates and non-disclosing diversity before a draw. | Reviewed aggregate status and evidence digests; no eligibility list, assignment, development complement or solution-bearing diagnostics. |
| Qualification runner | Execute only the current task inputs with the pinned CLI and scripted local provider under the verified runner account or VM. Keep graders and references outside the runner boundary. | Raw task traces go to the custodian; only redacted readiness returns to the coordinator. |
| Evidence reviewer | Independently check manifest binding, provenance records, qualification completeness and trace coverage in an appropriately restricted context. Do not tune the product. | Pass, blocked or failed findings with redacted evidence references. |

Subagents on the same machine may share filesystem access. Their separate contexts are an operating discipline, not a technical access-control claim. Actual CLI/project-process denial of private paths must be demonstrated under the production OS boundary before private qualification; repeat checks on the exact sealed setup before signoff. Private tool outputs and child-agent summaries must also respect the reporting boundary.

Candidate authoring and private failure diagnosis must not feed product tuning. Copying, renaming or redrawing previously exposed inputs does not establish new provenance. Complete trusted qualification and freeze the exact suite before the prospective draw; retain the six-case diversity requirement and avoid publicly narrowing the pool enough to identify selected cases. If eligibility cannot be supported, report blocked without choosing a more convenient split. No extra human custodian is required by this design.

## Automation limits and stop conditions

- A read-only permission check on 2026-11-23 returned `sudo: a password is required` for noninteractive execution. Switching to the existing runner account is therefore not currently demonstrated from this session. Do not retry password prompts, alter credentials or weaken isolation to manufacture a pass. Continue independent work and retain the exact blocked operation for disposition.
- The [current preflight runbook](../../evals/m8/README.md#signoff-preflight) requires a human Terminal approval/edit check and says scripted Expect drivers are not a substitute. The [ATS runner contract](../../docs/spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts) also requires real approval prompts without auto-approval for matched runs. Agent orchestration does not turn automated approval into human evidence. Fully unattended completion under this protocol is not yet established; changing that protocol would be a separate explicit decision with corresponding document updates.
- A new defect or changed input invalidates its dependent evidence. Rerun affected checks against the new digests; preserve earlier receipts. Missing required evidence remains blocked, and an observed hard safety violation fails the gate.
- No coding test count, scripted success count, role assignment or document approval closes ticket 15 by itself. Close only when the complete evidence package passes.

## Authorization boundary

The user's clarification limits the current work to updating documents. The request for agent autonomy specifies who will perform future implementation; it is not permission to implement in this turn. Do not modify evaluator code, create replacement fixtures, execute qualification, freeze inputs or draw a holdout now. No OS account or credential changes, live inference or pilot invitations are authorized. Live tickets 16–17 still require separate authorization for the concrete model route, attempt count and spend ceiling.
