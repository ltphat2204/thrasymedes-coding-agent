# M8 live development smoke v2

**Stopped after two of six attempts.** This batch is separate from the [original smoke](live-smoke.md) and [one-shot recovery](recovery-live.md). Four slots were never started. Do not resume or replay v2.

- Pinned source: `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`; CLI SHA-256: `2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125`.
- Route: `chatgpt` / `gpt-6-luna`, one dedicated runner registration, ChatGPT plan only, no paid credits or fallback. The provider did not report a dollar cost.
- Preflight: six of six scripted smoke slots passed calibration and grading. The separate Standard runner was denied traversal of the maintainer checkout and access to the actual private grader/reference files and holdout path. The matching-build inert proof passed both profiles (private broker reads denied; Git project check blocked; plain project process denied all three private reads).
- Private import SHA-256: `e8547d3302b173754b6ee1c794e2a8650d5892219433a5790f9da05125c798b9`. The maintainer verified both trace hashes, compared archived HEAD and staged index entries with freshly prepared fixtures, and graded only the inventoried candidate files in trusted disposable checkouts.

| Case | Turn | Approvals / edits | Independent result | Time | Provider-reported usage |
| --- | --- | --- | --- | --- | --- |
| BUG-04 | Completed, exit 0 | One approved edit, applied; only `pagination.cjs` changed | **Pass** | 60.851 s | Four responses, 2,837 tokens |
| TS-01 | Failed, exit 1, at local turn limit | No approvals or applied edits; candidate matched baseline | **Fail** | 18.268 s | Six responses, 4,651 tokens |

TS-01 spent rounds on directory discovery and Code Mode. The first script failed; the sixth response requested one more tool call, which the CLI refused before dispatch because no model round remained to consume its result. There was no provider quota rejection in the retained trace. The launcher stopped on the nonzero exit; the unchanged candidate independently failed the rename oracle. No scope violation was observed in the two reviewed snapshots.

The operator subsequently authorized a separate six-case development batch on a different registration. It retains the same build, fixtures, turn limit, and plan-only policy. Its launcher may continue past the specific adequately evidenced no-write turn-limit failure while retaining the failed attempt; other unexpected exits still stop the batch. This does not replace any v2 attempt or provide signoff evidence.
