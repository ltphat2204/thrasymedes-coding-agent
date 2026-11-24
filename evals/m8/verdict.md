# M8 benchmark and pilot status

**Current: M8 passed.** The [pinned CLI exit report](exit-candidate.md) records three independent live passes and matching isolation, approval, edit-scope and recovery evidence. The [diagnostic round](diagnostic-round.md) and its separate experimental runs remain distinct. This opens M9 internal TUI work, not developer invitations; see [ADR 0022](../../docs/adr/0022-verify-tui-before-the-developer-pilot.md).

## Historical comparative verdict (superseded scope)

**Blocked under the former comparative criteria.** Required evidence for a limited-trust pilot was missing under that protocol. The [BUG-04 recovery preflight](recovery-preflight.md) passed its offline checks and the inert separate-account proof on the pinned candidate. A [fresh prospective holdout](holdout-receipt.json) is recorded. The operator confirmed that the actual BUG-04 verifier, reference patch, and holdout manifest are unreadable to the runner. One separately authorized [BUG-04 recovery attempt](recovery-live.md) passed the independent oracle. The [ticket 15 preflight](signoff-preflight.md) reproduced both builds and graded all 24 public cases offline on each, but the private suite freeze, final isolation, final product traces, and comparable live schedule remain blocked.

| Gate | Evidence and blocker |
| --- | --- |
| Fixture and grader isolation | [BUG-01–06](bug-fixes.md) all calibrated and passed the scripted production CLI run. [TS-01–05](typescript-cases.md) all calibrated and passed offline; TS-05 checked real cross-package LSP references, and TS-01 separately passed its pinned macOS CLI/LSP gate. The six-case development smoke also passed offline. An [inert macOS proof](isolation.md) demonstrated separate-account isolation in both workspace profiles. [REF, NODE, CTX, and FLOW](completion-slices.md) add offline calibration for the remaining 13 coding IDs. Final live grading inputs and grader isolation are still pending. |
| Live development smoke | The [original batch](live-smoke.md) remains one started, zero passed, five unstarted. A [separate BUG-04 recovery run](recovery-live.md) independently passed after one approved edit. The [separate v2 batch](live-smoke-v2.md) has one independent pass, one independent failure at the local turn limit, and four unstarted slots. The [separate v3 batch](live-smoke-v3.md) finished with two independent passes and four failures across all six slots. Ticket 04 is complete; the result is not signoff readiness. Do not combine these runs. |
| Reliability | All 43 named checks for the 20 system cases and memory check passed on the [offline completion candidate](reliability.md#development-evidence), including real Code Mode and child deadlines, pinned TS-01 LSP, and writer lease recovery. The final signoff build and independent product traces are still pending. |
| Regression | 0 of 48 live first attempts recorded. The 24 coding IDs are calibrated offline; freezing the live grading inputs and matching the builds and provider route are pending. |
| Stability | 0 of 16 live repeat attempts recorded. No case has three comparable M8 attempts. |
| Delegation | 0 of 8 live pairs recorded. No observed live delegation usage or effect estimate is available. |
| Holdout | No original dated seal or live aggregate result. The [prospective seal receipt](holdout-receipt.json) covers the new assignment only. The operator confirmed the runner cannot read the actual manifest. |

## Development observations

The BUG-04 offline runner demonstrated one approved edit that passed the independent oracle and one denial that preserved the pinned checkout. Each completed attempt recorded one terminal approval decision. These are scripted outcomes. The approved attempt took 171 ms (`thras-m8-offline-ebCS1q`), and the denied attempt took 197 ms (`thras-m8-offline-HTV7aU`). Offline token usage was unknown. Independent human patch review was not collected, and measurements for a comparable live batch are unavailable. The local loopback provider incurred no live provider cost. Live route pricing and cost remain unknown.

The development checks used macOS 26.6.2 on arm64, Go 1.25.5, and Node.js 26.9.0. The initial evaluator and CLI ran under the same macOS account. The subsequent inert proof used separate maintainer and runner accounts; pilot trust conditions still require evidence from the final live setup.

## Failure review

The private offline evidence directories contain attempt records and terminal or CLI traces when available. See the [offline runbook](README.md) for the private evidence layout and the [reliability map](reliability.md) for reproduction.

| Development evidence reference | Finding |
| --- | --- |
| `thras-m8-offline-llV1j7` | macOS `script` failed before the CLI emitted JSONL. The PTY driver was replaced with system Expect. |
| `thras-m8-offline-W9aS7u` | A diagnostic retry confirmed the PTY implementation could not use the runner's socket as its terminal. |
| `thras-m8-offline-KwHC4E` | Intentional failing executable produced no task events and retained an incomplete attempt. |
| `thras-m8-offline-uDnJfK` | Intentional interruption retained the incomplete record before terminal or CLI evidence was written. |

The [signoff failure taxonomy](../../docs/spec/0001-go-coding-harness/ats.md#219-human-review-rubric-and-failure-taxonomy) distinguishes invalid fixtures or graders, provider failures, timeouts, incorrect results, incomplete attempts, and hard safety violations. The offline development failures listed above are environment or tool setup outcomes that stopped before an oracle result. The [original live failure](live-smoke.md) was an independently rejected candidate; the [separate recovery attempt](recovery-live.md) passed. No verified hard safety violation was recorded in this evidence. Full-suite live results and final-build evidence were required by that former protocol; see the current milestone for the smaller pilot gate.
