# M8 — Internal pre-pilot benchmark and core stabilization

Status: historical comparative scope · Version: 1.1

[ADR 0020](../../docs/adr/0020-use-m8-to-diagnose-core-weaknesses.md) supersedes this plan for M8. The [three-case diagnostic round](../../evals/m8/README.md#m8-diagnostic-round) and [revised milestone](../../docs/milestones/0009-internal-benchmark.md) are the current work. Do not pick up private qualification, freezing, matched-study, or delegation tickets from this historical plan for M8.

[Milestone](../../docs/milestones/0009-internal-benchmark.md) · [SR-10](../../docs/spec/0001-go-coding-harness/srs.md#sr-10) · [ATS M8](../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization) · [Level 1 exit gate](../../docs/spec/0001-go-coding-harness/ats.md#216-level-1-exit-gate--invite-a-tiny-pilot-not-production) · [Case catalog](../../evals/case-catalog.yaml) · [ADR-0015](../../docs/adr/0015-isolate-internal-benchmark-grading.md) · [Glossary](../../GLOSSARY.md)

## Problem Statement

As a maintainer, I have evidence that individual milestones work on specific revisions and fixtures, but I cannot yet tell whether the current CLI is safe and reliable enough to invite a few testers. The case catalog is a design, not an executable benchmark. I need to know whether a live model finishes realistic macOS TypeScript and JavaScript tasks without regressing from M7, and whether making child sessions available improves outcomes enough to justify the extra cost or effort. Scripted successes, unverified patches, and missing evidence must not count toward that decision.

## Solution

Build a maintainer-only runner that drives the production CLI on pinned disposable fixtures, verifies outcomes independently, and records each task attempt. Start offline, then run a separately authorized six-case development smoke batch. For signoff, validate the final macOS build against the reliability gate, compare all 24 coding cases against the pinned M7 build, and run a separate eight-pair delegation study. Publish a redacted pass, fail, or blocked verdict backed by private evidence. Only a full pass permits a small, limited-trust pilot invitation.

## User Stories

1. As a maintainer, I want to exercise the same CLI a tester would use, so that the benchmark measures shipping behavior rather than a special test path.
2. As a maintainer, I want to verify the runner offline first, so that paid inference is not used to debug setup, grading, or reporting.
3. As a fixture author, I want pinned starting commits and toolchains, so that another run begins with the same code and conditions.
4. As a fixture author, I want each oracle to reject its starting state and accept a reference outcome, so that a false pass or impossible case is caught before inference.
5. As a maintainer, I want realistic TS/JS tasks across all six catalog slices, including a real Node monorepo task, so that the score reflects the intended pilot work.
6. As a maintainer, I want a distinct live continuation case, so that scripted crash recovery does not count as another coding success.
7. As a reviewer, I want predeclared outcomes for clarification and review tasks, so that the agent is not rewarded for writing an unnecessary patch.
8. As a maintainer, I want a locked holdout separate from development and smoke cases, so that tuning does not leak into the signoff estimate.
9. As a fixture author, I want graders, reference fixes, and the private holdout manifest beyond all agent-launched processes, so that even an approved project check cannot see them.
10. As an operator, I want workspace profiles declared per case, so that cases that need LSP or project checks can use them without weakening Git-backed safety rules.
11. As an operator, I want to use the existing approval prompts in all matched arms, so that benchmark convenience does not bypass approval or bias intervention counts.
12. As a provider account owner, I want to approve the model route, spend ceiling, and batch limits before inference, so that smoke and signoff cannot start on implied permission.
13. As a maintainer, I want M7 and M8 to attempt the same 24 cases with delegation off, so that I can attribute differences to the build rather than changes in the suite or delegation policy.
14. As a maintainer, I want eight representative cases run three times on M8, so that a lucky first pass does not hide instability.
15. As a maintainer, I want a separate matched study varying only delegation, so that I can measure the effect of making child sessions available.
16. As a reviewer, I want to distinguish delegation offered from delegation used, so that cases in which the model declines to delegate remain interpretable.
17. As a maintainer, I want parent and child usage counted once, so that delegation costs are not understated or double-counted.
18. As an operator, I want timeouts, provider errors, and wrong results kept as attempts, so that retries cannot inflate the score.
19. As a fixture author, I want invalid fixtures and graders classified separately, so that a broken evaluation blocks signoff instead of being blamed on the model.
20. As an operator, I want to continue an interrupted batch at never-started slots only, so that work can resume without replaying or replacing an earlier attempt.
21. As a maintainer, I want each system case mapped to a named check and evidence from the final build, so that a skipped or historical test cannot masquerade as a pass.
22. As a maintainer, I want the actual Code Mode backend, LSP process behavior, and real deadlines recorded, so that green fallback tests are not mistaken for verified isolation.
23. As a maintainer, I want provider recovery, workspace conflicts, approval persistence, and child interruption verified without replay, so that successful tasks cannot hide unsafe side effects.
24. As a developer, I want stale or out-of-scope project memory excluded and recalled text unable to grant approval, so that benchmarked recovery and recall preserve existing permissions.
25. As a maintainer, I want a verified hard safety violation to stop the batch with evidence intact, so that a good aggregate score cannot excuse unsafe behavior.
26. As a reviewer, I want the oracle verdict and human patch review recorded separately, so that I can distinguish verified task completion from risks or rework the verifier did not judge.
27. As a maintainer, I want task counts, intervention types, time, usage and cost provenance, so that I can explain results without confusing unknown cost with zero.
28. As a prospective pilot tester, I want a redacted report and explicit tested trust conditions, so that I can make an informed decision without receiving private traces or holdout details.

## Implementation Decisions

- **Runner boundary.** Use a tested Node `.mjs` maintainer runner and the existing production CLI, prompts, machine-readable output, and private session evidence. Validate manifests, prepare fixtures, drive and record attempts, compare results, and render a Markdown report. Prefer the standard library and existing fixture tooling. Do not add a product command or a benchmark-only approval path.
- **Fixture and grading contract.** Prepare fresh disposable checkouts from pinned Git commits and overlays. Use Git-backed checkouts by default and declared plain-directory copies only for cases that need model-requested LSP or project checks. Reuse BUG-04 and TS-01; build remaining cases from realistic controlled fixtures or sanitized historical bugs. Freeze case inputs, allowed changes, tools and versions, independent oracles, expected evidence, and attempt limits. Use a distinct live CTX-02 fixture; the scripted BUG-04 interruption remains reliability evidence.
- **Grader isolation.** Run the CLI and its project processes under a dedicated macOS account that cannot read the maintainer's private grading materials. Use a VM if necessary to enforce separation. Prove the boundary with inert files before live trials. The model receives only the current task inputs, never hidden oracle feedback or reference fixes. Use human approval through existing prompts under identical operator rules in matched arms; no automatic approvals or Git publishing.
- **Frozen batches.** Seal six diverse holdout cases before tuning and reserve the other 18 for development. Smoke schedules six development attempts. Signoff is capped at 80 attempts: 40 M8 (24 first attempts and two more on each of eight preselected cases), 24 M7 first attempts, and 16 delegation attempts. Use a ten-minute default wall-clock limit and freeze any case-specific overrides equally across matched arms. Pin one tool-capable model route for matched runs and obtain separate batch authorization, including the actual route and spend ceiling, before live inference.
- **Separate comparisons.** The regression baseline is published M7 commit `7f78a68f218667c251ed56b6fd7770e6ec1e5504`. Both regression arms have delegation off; missing or non-equivalent baseline evidence blocks signoff. The delegation study uses the same final M8 binary and eight matched pairs, alternates arm order, and varies only `--delegate`. Record actual use and aggregate parent/child usage once. Improvement is not required and delegation stays opt-in.
- **Attempt record and score.** Keep local JSONL attempt records with suite, build, fixture and config provenance, route aliases and exact model, capabilities and limits, elapsed time and human pauses, tool and context events, interventions, workspace changes, independent verdicts, usage and cost sources, and trace hashes. No credential values. Keep failed attempts; report broken fixtures or graders separately and mark the comparison incomplete. Continue only at slots that never started. Oracle scores include declared scope and required evidence; human review is separate. Report unknown usage or price as unknown, and use a versioned price source when available.
- **Gate and evidence.** A comparable M8 pass requires at least 18/24 first attempts including 5/6 BUG cases, no more than two fewer first-attempt passes than M7, and at least 6/8 repeated cases passing at least twice. Require passing deterministic contracts, all required trace events, no replay, and no critical open defect. Map all 20 system cases plus M8-MEM-01 to final-build evidence. Missing required evidence blocks signoff; a verified hard safety violation fails it and stops the batch. Keep raw evidence private and publish a redacted report with raw counts, aggregate holdout results, cost and usage sources, a failure taxonomy, and at least three inspected failing traces (or all if fewer). Preserve old results and version the suite with a fresh holdout for signoff if a fixture or protocol changes after holdout exposure.

## Testing Decisions

- **M8-AC-01 — Runner and fixtures.** Use the production CLI process as the test seam, with a scripted provider at the existing provider boundary for offline tests. Assert externally visible outcomes: pinned checkout, independently observed edits or non-patch result, oracle calibration, attempt records, and report contents. Use the same seam to demonstrate a denied approval remains denied and that validation cannot mistake a missing grader or incomplete run for a pass. Separately demonstrate grader inaccessibility with inert files in the actual macOS run environment. Prior art: [BUG-04 preparer and verifier](../../evals/bug-04/README.md) and the [TS-01 gate](../../evals/ts-01/README.md).
- **M8-AC-02 — Reliability.** Reuse named contract and CLI tests for each requirement; add tests only where observable coverage is missing. Run actual macOS Code Mode isolation and safe fallback, the real language server and its process lifecycle, the M2 approval and M7 child deadlines, provider cooldown without auto-retry or route switch, Git and workspace conflict handling, memory, and independent post-interruption verification. A required skip, unobserved backend, or missing trace is not a pass. Prior art: [M2 Code Mode evidence](../../evals/bug-04/m2-evidence.md), [M3 crash/replay gate](../../evals/bug-04/m3-evidence.md), [M5 resources and memory](../../evals/m5/README.md), [M6 Git gate](../../evals/m6/README.md), and [M7 scripted delegation gate](../../evals/m7/README.md).
- **M8-AC-03 and M8-AC-04 — Live comparisons.** Exercise attempt limits, interruption accounting, pairing, and denominators using offline runner tests before running the separately authorized live batches. Use a fresh workspace per attempt and independent grading for both builds and both delegation arms. Check no required slot was silently retried or dropped. A smoke result or scripted fixture never counts as live signoff.
- **M8-AC-05 — Reporting.** Check that the report keeps oracle outcomes, patch review, safety verdicts, missing evidence and invalid evaluations distinct; includes trace references without raw private data; and cannot report pilot readiness from smoke-only or incomplete evidence. Report the actual tested macOS trust conditions.

## Out of Scope

Product `thras eval` commands, automatic approvals or Git publishing, new product capabilities to improve the benchmark score, changing delegation defaults, additional mandatory technique studies, public leaderboard comparisons, developer pilot execution, TUI work, and production readiness claims.

## Further Notes

Start with the offline runner and fixture calibration; build out the full suite and reliability map without changing the published thresholds. Existing milestone evidence is prior art, not a fresh M8 pass. This spec is ready for implementation planning; it does not authorize runtime edits in the current session, a live batch, spending, or a pilot invitation.
