# M8 BUG-04 failure review and recovery proposal

**Status:** Design approved; implementation not started · **Revision:** 1.0 · No implementation or live run approved by this document.

Implementation requirements and acceptance checks are in the [ready-for-agent spec](../m8-bug-04-recovery/spec.md).

[Recorded attempt](../../evals/m8/live-smoke.md) · [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) · [ATS §21.5–21.6](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation) · [Live smoke ticket](issues/04-run-authorized-live-smoke.md)

## What failed

- **Verified result:** The live BUG-04 attempt at `48ce968` completed in 18.326 s, but the pinned workspace was unchanged and the independent oracle reproduced the pagination overlap. There was no edit proposal or approval. The retained attempt is a failure: **1 of 6 started, 0 passed**.
- **Verified trace:** The maintainer copy matches the published trace SHA-256. The provider returned five tool-call rounds, then an ordinary final response without tools. Three calls used Code Mode; one returned a JavaScript failure, and one completed while reporting unsuccessful reads in its summary. Two direct reads failed: one addressed an inaccessible file, the other used `.` as a file path. The final response asked for a path or source instead of claiming a fix. Raw payloads stay private.
- **Confirmed product gap:** The [SRS capability matrix](../../docs/spec/0001-go-coding-harness/srs.md#3-capability-matrix) calls for repo discovery. The broker advertises [`read_file`](../../internal/broker/read.go) for known file paths but neither it nor the [Code Mode API](../../internal/broker/code.go) offers directory discovery. A file reader rejecting `.` is expected, not a path-validation bug. Making directory reads legal or opening a shell would be the wrong fix.
- **Not established:** The model used six responses, the current [turn limit](../../internal/agent/turn.go). It ended with a normal final response, not a recorded limit, quota, or provider failure. One failed script does not show a runtime defect, and no evidence shows an approval malfunction. This trace supports a discovery gap, not a guarantee that discovery alone makes the model produce a correct fix.

## Round 1 — agreed decisions

| Question | Agreed decision |
| --- | --- |
| **Q1 — Pause the live batch?** | Yes. Keep the failed slot, leave the five unstarted slots untouched during this review, and do not mix a changed build or protocol into the current batch. Verify privately that the holdout is sealed before tuning; do not inspect its cases. |
| **Q2 — Fix general workspace discovery, not this fixture?** | Yes. Design one bounded, brokered, read-only directory listing that works in Git-backed tasks and plain workspaces. Do not put BUG-04 paths, reference material, or oracle feedback into prompts. Add recursive search or a Code Mode alias only if a separate requirement or test justifies it. |
| **Q3 — Separate completion from verification?** | Yes. Keep CLI `completed` meaning “the turn ended normally.” Make the benchmark display the independent verdict beside turn status and observed edit/approval evidence; a completed no-edit repair is still a failed attempt if its oracle rejects it. Do not declare all read-only or no-change turns failures. |

## Round 2 — agreed decisions

| Question | Agreed decision |
| --- | --- |
| **Q4 — Who can list?** | Expose one direct, read-only Tool Broker operation to ordinary parent coding sessions, in both Git-backed and plain workspaces, without an approval prompt. Deny attempts from Code Mode, delegated children, and pinned reviews in v1. A listing does not authorize a read beyond existing scope, an edit, a project check, or any Git operation. |
| **Q5 — What can a listing reveal?** | `list_directory({path: "."})` lists the root; any other input must be a clean workspace-relative directory. Return immediate usable paths and their kind only; no contents, absolute paths, or recursion. Exclude dot-prefixed entries (and deny traversal into hidden directories), Git metadata and aliases, links, special files, unsafe names and paths containing known credential values. Inspect at most 256 entries plus an overflow check and return at most 8 KiB. Report truncation and do not imply the result is exhaustive or that a visible filename is safe to share outside the task. Use the broker's existing rooted path validation; point valid missing-file reads to the listing tool without weakening read rules. |
| **Q6 — What counts as evidence?** | Derive turn status, requested and decided approvals, and applied or unknown edits from existing structured records. Use the private session journal for nested Code Mode events, which are not shown in CLI JSONL; reuse workspace checkpoint outcomes where available. Treat missing evidence as unknown, not zero; unsuccessful outcomes, denied approvals, and no-op edits are not applied changes. Keep final workspace state and the independent oracle verdict separate. Publish only redacted evidence, and leave the CLI exit contract unchanged. |
| **Q7 — What can an offline pass claim?** | An offline production CLI regression is enough to verify the engineering change, not enough to say the model now solves the task. Require that check to fail before the fix and pass afterward; cover discovery to approved/denied edit, exclusions and caps, and correct grading of a no-edit failure and a legitimate no-change case. A live claim requires separately authorized evidence. Keep the decision about any later live batch separate from this design. |

## Implementation handoff

Wait for explicit implementation approval. Before benchmark-driven tuning, verify that the development/holdout split was sealed without inspecting holdout cases. Then work in this order: add the failing CLI regression, implement bounded discovery and rerun it, and add evaluator reporting with its own regressions. Keep live launch work out of this offline change.

| Change | Required offline evidence |
| --- | --- |
| Advertise a bounded workspace listing through the existing broker. Use root-relative names; make the root explicit; exclude Git metadata, links, outside paths, and private/credential data under the existing tool policy. Bound work and output, and disclose truncation. Make a missing-file error point to listing rather than suggesting broader permissions. No shell, policy widening, or new execution approval path. | A production CLI test with a scripted provider starts with an unknown filename and a failed read; checks that listing is advertised in Git-backed mode; discovers a file from the actual returned names; then reads and proposes a repair. Verify that refusal of the edit preserves the baseline, approval changes only the allowed file, and the independent oracle rejects/accepts the corresponding workspace. Add negative cases for path escape, Git metadata, links, truncation, and restricted roles before enabling the tool for them. |
| Record and report turn status, approval and edit counts, independent verdict, and a redacted failure category together. Extend the existing evidence path rather than adding a product command or a second ledger. | Offline receipts distinguish normal completion with no edit and a failing oracle, an approved repair with a passing oracle, and missing or invalid grading. Check that successful no-edit cases can still pass their own declared oracle. No final model text or exit code can substitute for a verifier result. |
| Check the existing live handoff before spending another slot. The [checked-in live launcher](../../evals/m8/start-live-bug-04.mjs) only launches BUG-04; the [six-case resume path](../../evals/m8/README.md#run-the-six-case-development-smoke-offline) is offline and uses scripted approval. Do not send an operator to the offline launcher for live smoke. | If resuming live is chosen, prove the real live-path preflight and receipt handling offline: verify a common batch identity and case inputs before inference, refuse started slots and pinned-input drift, keep human approval, and grade outside the runner. Inventory any already-staged live launcher before adding one. |

### Existing verification and limits

- `node --test evals/bug-04/regression.test.mjs`: **7 passed**, including baseline rejection and reference acceptance. This checks the fixture and grader, not live model behavior.
- `go test ./cmd/thras -run '^(TestRunReadsOnlyConfinedBoundedText|TestM6GitBoundaryBeforeAnyProposal|TestRunStreamsAReadAndRecordsItsHistory)$' -count=1`: passed. These are existing path, Git-boundary and CLI trace checks. The proposed discovery and reporting regressions have not been written or run.
- Keep the [Git approval boundary](../../docs/adr/0013-enforce-git-approvals-from-task-start.md) and [grader isolation](../../docs/adr/0015-isolate-internal-benchmark-grading.md). Do not hand-edit the failed candidate, raise turn limits on this evidence, switch models, or spend another attempt to debug tooling.
- After offline checks, choose a live policy separately: finish the original pinned batch unchanged if its inputs can be verified, or close it as partial and explicitly authorize a separate pinned validation batch. Neither turns the original BUG-04 failure into a pass. Final-build reliability, matched regression/stability, delegation, and signoff evidence remain separate M8 blockers; none is shown to be fixed by this proposal.
