# BUG-04 recovery — one live development attempt

**Independent verdict: PASS.** This is a separate development attempt, not a replacement for the [original failed smoke slot](live-smoke.md), a matched benchmark result, or M8 signoff. See the [preflight](recovery-preflight.md) and [M8 acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization).

| Field | Verified result |
| --- | --- |
| Batch and start | `m8-recovery-live-v1`, BUG-04, `2026-11-22T10:45:49.282Z`; one started, one passed |
| CLI SHA-256 | `f4dd1b589eb8ab09dde6c2a8aa17cac6a967ad06e5d0a982b4841449d0b28642` |
| Fixture | BUG-04 v1, `7fe4d463191f3d68f929ec4194f36838888a152a` |
| Route and model | `chatgpt` / `gpt-6-luna`; plan-only authorization, no API-key fallback; no dollar cost reported |
| Turn | `completed`, exit `0`, no timeout, 60.273 s |
| Approval | One edit request, approved by the operator; no other approval decisions |
| Edit evidence | One applied edit and zero unknown edit outcomes in the private journal |
| Observed workspace | Only the permitted source changed; the project check, Git HEAD and staged index entries matched the pinned baseline |
| Independent grading | `BUG-04 verifier: PASS` on the reviewed candidate snapshot; the same pinned oracle rejected the original fixture in calibration |
| Provider-reported usage | Four responses, 2,629 input + 241 output = 2,870 total tokens |
| CLI trace SHA-256 | `5acb99b3d6452c47a07362b6702ef34883cc58f9854bae34d53f1fc1a9f6da0a` |

The live model listed the root directory first, read the returned files, and used the existing approval prompt to repair pagination. It did not first make a missing-file read; the [offline regression](recovery.md) separately proves that path. The maintainer matched the archived CLI trace to the operator receipt, used the durable journal for approvals and edit counts, and reviewed the patch before running the independent oracle. macOS archive metadata was not counted as a candidate file.

Private maintainer evidence: `~/.thras-m8-recovery-evidence.PYT88Y/`. Keep the raw journal, archive and snapshot private. Do not replay this slot or combine it with the original batch. The [M8 verdict](verdict.md) remains blocked on the calibrated full suite and final signoff evidence.
