# M8 live development smoke v3

**Five of six attempts graded; one never started at this checkpoint.** Separate from the [original smoke](live-smoke.md), [one-shot recovery](recovery-live.md), and [v2](live-smoke-v2.md). Do not combine their counts. This is development evidence, not a signoff score.

Pinned source `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`, CLI SHA-256 `2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125`. Route: `chatgpt` / `gpt-6-luna` on the separately authorized registration, plan only, no fallback. Dollar cost was not reported.

| Case | Turn | Approval and workspace | Oracle | Elapsed | Reported tokens |
| --- | --- | --- | --- | --- | ---: |
| BUG-04 | Completed | One approved edit applied; only `pagination.cjs` changed | Pass | 14.672 s | 2,861 |
| TS-01 | Failed at six model rounds | No approvals or edits; unchanged baseline | Fail | 15.026 s | 4,111 |
| BUG-01 | Failed at two-minute turn deadline | Approval cancelled by the deadline; no edit started, unchanged baseline | Fail | 120.202 s | 1,069 |
| BUG-02 | Failed at two-minute turn deadline | Approval cancelled by the deadline; no edit started, unchanged baseline | Fail | 120.208 s | 1,607 |
| BUG-03 | Failed at two-minute turn deadline | Approval cancelled after 104.857 s at the prompt; no edit started, unchanged baseline | Fail | 120.207 s | 2,402 |

The maintainer matched trace and receipt identities, verified archived HEAD and index entries against trusted fixtures, reviewed workspace changes, and ran all five private oracles. No scope violation was observed. The runner archives and raw output remain private. Imported archive SHA-256: first three `8554dc2f8b237f17e583d8a9f46882e026081acd0b2f245c7d7deac1ca69d02c`, BUG-02 `ba62d80375bae3ffab8529934d42670f4f53faf1b0d33f991884ebf1018b3715`, BUG-03 `7425ad8d85aea6f3d089663d3c35da81cc47a18d0bf3fb6b4574387deb5909f1`.

The continuation launcher pins the reviewed receipts and their observed trace digests, keeps the same schedule and registration, and can claim only previously unstarted slots. Only BUG-06 remains. Before that live slot, use the non-networked Terminal check for an inert human-approved edit on the same CLI and runner account. A new unexpected failure stops the batch; no prior attempt is retried or reclassified as a pass.
