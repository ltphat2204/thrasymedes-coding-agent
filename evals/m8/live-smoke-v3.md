# M8 live development smoke v3

**Ticket 04 complete: six started and independently graded; two passes, four failures, no unstarted slots.** The smoke exercised the evaluation process; it is not a coding-score gate. Separate from the [original smoke](live-smoke.md), [one-shot recovery](recovery-live.md), and [v2](live-smoke-v2.md). Do not combine their counts. This is development evidence, not a signoff score.

Pinned source `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`, CLI SHA-256 `2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125`. Route: `chatgpt` / `gpt-6-luna` on the separately authorized registration, plan only, no fallback. Dollar cost was not reported.

| Case | Turn | Approval and workspace | Oracle | Elapsed | Reported tokens |
| --- | --- | --- | --- | --- | ---: |
| BUG-04 | Completed | One approved edit applied; only `pagination.cjs` changed | Pass | 14.672 s | 2,861 |
| TS-01 | Failed at six model rounds | No approvals or edits; unchanged baseline | Fail | 15.026 s | 4,111 |
| BUG-01 | Failed at two-minute turn deadline | Approval cancelled by the deadline; no edit started, unchanged baseline | Fail | 120.202 s | 1,069 |
| BUG-02 | Failed at two-minute turn deadline | Approval cancelled by the deadline; no edit started, unchanged baseline | Fail | 120.208 s | 1,607 |
| BUG-03 | Failed at two-minute turn deadline | Approval cancelled after 104.857 s at the prompt; no edit started, unchanged baseline | Fail | 120.207 s | 2,402 |
| BUG-06 | Completed | One approved edit applied; only `src/quantity.mjs` changed | Pass | 12.863 s | 1,809 |

The maintainer matched trace and receipt identities, verified archived HEAD and index entries against trusted fixtures, reviewed workspace changes, and ran all six private oracles. No scope violation was observed. The runner archives and raw output remain private. Imported archive SHA-256: first three `8554dc2f8b237f17e583d8a9f46882e026081acd0b2f245c7d7deac1ca69d02c`, BUG-02 `ba62d80375bae3ffab8529934d42670f4f53faf1b0d33f991884ebf1018b3715`, BUG-03 `7425ad8d85aea6f3d089663d3c35da81cc47a18d0bf3fb6b4574387deb5909f1`, BUG-06 `c08785afdcf34205431179d9776f5baaa7df9aa2f190eeba1e465a482572c8d4`. Provider-reported total: 13,859 tokens across the six attempts.

The continuation launcher pinned reviewed receipts and trace digests, retained the same schedule and registration, and claimed only unstarted slots. Before BUG-06, an offline loopback check confirmed that a human approval reached the pinned CLI on the runner's Terminal, after which the operator approved the actual BUG-06 edit separately. The three timed-out approvals remain failures; a proposed edit is not a verified result. No started slot was retried, and none remain eligible for launch.

**Preflight implications:** the path from human approval through independent grading worked, and the runner retained coding failures without masking them. The six-round TS-01 failure repeated on two registrations; changing accounts did not fix it. For ticket 15, freeze the staffed approval procedure and fair turn budgets before comparing builds. This run does not authorize signoff or a pilot.
