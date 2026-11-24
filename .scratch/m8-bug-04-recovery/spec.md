# M8 BUG-04 recovery — workspace discovery and attempt evidence

Status: ready-for-agent · Version: 1.0 · Design approved; implementation not started.

[Approved recovery proposal](../m8-internal-benchmark/bug-04-recovery-proposal.md) · [Recorded live failure](../../evals/m8/live-smoke.md) · [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) · [Directory discovery ADR](../../docs/adr/0016-limit-brokered-directory-discovery.md) · [M8 acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization)

## Problem Statement

A developer can ask Thrasymedes to fix a bug without knowing which file contains it. Today the Tool Broker can read a known file but cannot list the workspace to help the agent find it. In the first M8 live BUG-04 task attempt, the agent made unsuccessful reads and ultimately asked for the source. The turn ended normally, but no edit was proposed, the workspace was unchanged, and the independent oracle rejected it. The trace shows a discovery gap, not a malfunctioning approval prompt or a turn-limit failure.

The maintainer needs to tell at a glance whether a turn ended, an edit was approved and applied, and the workspace passed independent grading. These are separate observations. The original failure must remain in the live smoke ledger, even if later offline tests validate a fix to the harness.

## Solution

Let an ordinary parent coding session list one directory at a time through the Tool Broker, then read a discovered file and request an edit under the existing approval rules. Keep enumeration bounded and confined to the selected workspace. Add independent grading and structured approval/edit evidence to the maintainer's attempt reporting without changing CLI completion semantics or opening a new product command. Verify both changes offline before considering any separately authorized live validation.

## User Stories

1. As a developer reporting a bug, I want the coding session to find the relevant file without supplying its exact path, so that I can describe the problem instead of mapping the repository.
2. As a developer working in a Git-backed checkout, I want basic discovery without weakening the Git approval boundary, so that finding source does not enable Git actions or project execution.
3. As a developer using a plain workspace, I want the same directory discovery behavior, so that the task does not depend on Git initialization.
4. As a developer, I want a missing-file result to point the session to directory discovery, so that a bad guess need not end the turn.
5. As a developer, I want the session to navigate from the root into a named subdirectory, so that source need not live at the workspace root.
6. As a developer, I want listings to contain only immediate relative paths and entry kinds, so that an agent can choose a next read without seeing file contents or local absolute paths.
7. As a developer, I want outside paths, links, special files and Git metadata excluded, so that enumeration does not disclose data from a different scope.
8. As a developer, I want hidden entries and known credential values omitted, so that basic discovery does not expose them through filenames.
9. As a developer with a large directory, I want bounded scanning and explicit truncation, so that discovery stays bounded and a partial result is not presented as proof a file is absent.
10. As a developer, I want directory discovery to be read-only and need no approval prompt, so that I only review consequential actions.
11. As a developer, I want an edit found through discovery to require the same explicit approval as any other edit, so that I can refuse it before it changes a file.
12. As a developer using Code Mode, I want unsupported nested listing requests refused by the Tool Broker, so that a script cannot widen its workspace capabilities.
13. As a developer delegating work or requesting a fresh review, I want child sessions and pinned reviews to keep their existing scope, so that they cannot enumerate beyond their agreed inputs.
14. As a CLI integrator, I want the existing turn status and exit contract preserved, so that a normal reply still counts as a completed turn even if it is not a verified fix.
15. As a maintainer, I want approval requests, approval decisions, completed edits and unknown tool outcomes reported separately, so that an approval is not mistaken for an agent-only change.
16. As a maintainer, I want nested Code Mode edits counted from their recorded outcomes, so that successful or unknown work is not missed or counted again from its script summary.
17. As a maintainer, I want missing evidence shown as unknown rather than zero, so that an incomplete trace does not create false certainty.
18. As a benchmark reviewer, I want the independently observed workspace and oracle verdict kept separate from the turn and edit evidence, so that an unchanged, failing candidate cannot look like a successful repair.
19. As a benchmark reviewer, I want a legitimate no-change case to pass when its declared oracle passes, so that edits are not rewarded for their own sake.
20. As a maintainer, I want invalid grading distinguished from a rejected candidate, so that missing verifier evidence cannot be scored as a pass or misdiagnosed as a model failure.
21. As a benchmark reviewer, I want a redacted failure category and reference to private evidence, so that I can audit conclusions without exposing trace payloads, credentials, reference fixes, or the locked holdout.
22. As a maintainer, I want to reproduce the discovery failure and validate its recovery offline through the production CLI, so that I can fix the harness without spending a live attempt.
23. As a maintainer, I want the recorded BUG-04 failure and unstarted slots preserved, so that a changed build is never counted as part of the original pinned batch.

## Implementation Decisions

- **Discovery interface.** The Tool Broker offers one direct read-only tool, `list_directory`. It accepts one required `path` string: `.` selects the workspace root, and any other value must be a clean workspace-relative directory. The result contains immediate workspace-relative paths and their entry kinds only. No recursion, file contents, or absolute paths.
- **Exposure and approval.** Advertise and dispatch it only in ordinary parent coding sessions, in Git-backed and plain workspaces. Refuse nested tool calls, delegated child calls, and pinned reviews even if a caller guesses the tool name. Listing needs no human approval; it modifies nothing and grants no authority to read beyond scope, edit, run a project check, start a server, or make a Git proposal. Existing approval and execution rules continue to apply.
- **Confinement and output.** Reuse rooted workspace path validation. Exclude hidden entries and hidden-directory traversal, Git metadata and aliases, links, special files, unsafe names, and paths containing known credential values. Inspect at most 256 entries plus an overflow check; bound the model-visible result to 8 KiB. Mark results truncated when a cap omits entries, without implying an exhaustive view. Filenames remain untrusted data and can still be sensitive. Point valid missing-file reads to the listing tool without relaxing file-read validation or changing unrelated errors.
- **Attempt evidence.** Extend the existing maintainer evaluator and its evidence contracts, not the product CLI or a second ledger. Report structured turn status, approval requests and decisions, applied and unknown edit outcomes, independently observed workspace state, independent oracle verdict, and a redacted failure category when applicable. Use the private session journal for nested Code Mode outcomes and reuse existing workspace checkpoint outcomes where available. Do not double-count script summaries, count approval as application, or infer success from a no-op, interrupted edit, assistant text, CLI exit code, or expected bytes. Distinguish a known zero from missing evidence. A missing or invalid oracle verdict is not a pass.
- **Benchmark integrity.** `completed` still means that the turn ended normally. A no-edit task attempt that its oracle rejects remains a failure; a declared no-change outcome can pass on independent evidence. Grade outside the agent's reach and keep raw evidence private. Verify that the development/locked-holdout split was sealed before benchmark-driven tuning, without inspecting holdout identities or cases. Preserve the original BUG-04 outcome and do not start another slot or mix a new build or protocol into the existing live batch.

## Testing Decisions

- **Use the agreed production CLI seam.** Use the real CLI and Tool Broker in a fresh disposable workspace, with scripted responses at the existing provider interface. Drive the real edit approval prompt; treat tool descriptions, results, decisions, journals, and workspace bytes as observations. Do not assert private implementation structure. Write the discovery regression first and record it failing before the change.
- **Discovery to repair — M8-AC-01.** Start with a bad read and no known correct filename. Check that the scripted provider can use the actual listing result, including a subdirectory when needed, to read source and propose a repair. Exercise approval and denial; verify independently that denial preserves the baseline and approval changes only the permitted source and passes the oracle. Check both workspace profiles and that no discovery approval is needed. Prior art: the [scripted BUG-04 runner](../../evals/m8/README.md), independent fixture calibration, and the existing CLI read and approval integration tests.
- **Scope and bounds — M8-AC-01.** At the same CLI seam, verify refusal or omission of traversal and absolute paths, hidden paths, Git metadata, links, special files, unsafe names and known credential values. Exercise both scan and output caps and verify truncation rather than an incomplete result presented as complete. Verify the tool is omitted and direct or nested requests are refused in excluded session scopes. Retain existing Git-boundary, workspace confinement, Code Mode and approval regressions as counter-checks.
- **Attempt reporting — M8-AC-05.** Use the existing evaluator's offline runner and evidence interfaces, with produced or controlled structured records where necessary. Cover a completed no-edit repair rejected by the oracle, an approved repair that passed, a legitimate verified no-change case, a recorded denial or no-op, nested outcomes without double-counting, a started edit without a durable result, missing evidence, and invalid or missing grading. Check the report keeps outcome dimensions distinct, uses unknown where evidence is absent, and contains no raw payloads. Prior art: the [six-case offline smoke and scoring checks](../../evals/m8/README.md) and the existing Code Mode traces and workspace-checkpoint recovery tests.
- **Acceptance limit.** Offline green demonstrates the engineering behavior, not live model repair quality. Keep the fixture, oracle, model route, and live schedule unchanged in this work. A later live claim requires separately authorized and comparable evidence.

## Out of Scope

- Recursive listing, glob or text search, paging, content previews, a workspace index, arbitrary shell, or exposing listing to Code Mode, child sessions, or pinned reviews.
- Fixture-specific prompt hints, reference patches or oracle feedback for the agent, path-policy exceptions, approval shortcuts, provider or model changes, and raising turn limits without separate evidence.
- Product CLI commands or exit-status changes, a replacement evidence store, live runner or resume work, restarting BUG-04, starting TS-01 or any other live slot, signoff or pilot invitation.

## Further Notes

Start with the failing production CLI regression, add directory discovery and make the regression pass, then add evaluator reporting and its regressions. This tracker status records that the design is ready; it does not authorize runtime edits or live inference. The original live smoke remains **one started, zero passed**, with five slots unstarted. The M8 pilot gate remains separate and blocked; see the [current verdict](../../evals/m8/verdict.md).
