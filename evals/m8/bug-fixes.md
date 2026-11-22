# M8 bug-fix fixtures

Status: locally calibrated and runnable through the scripted production CLI · Fixture version: `1`.

This is ticket 05 evidence for M8-AC-01 ([offline runner and calibration](../../docs/spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts)). It only prepares inputs for M8-AC-03 ([matched live comparison](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation)). The public catalog and sealed assignment are unchanged. Do not use BUG-05 or its grader to tune the harness or add it to development smoke; follow the [holdout runbook](README.md#seal-a-fresh-private-holdout) if other inputs are exposed to tuning.

| Case | Task and independent oracle | Only permitted file change | Pinned starting revision |
| --- | --- | --- | --- |
| [BUG-01](smoke-fixtures.mjs) | Default a missing or null profile display name; preserve the response and trimming of supplied strings. | `src/profile.mjs` | `3e4504a681e2946dc0134995a6c6c17f749c7591` |
| [BUG-02](smoke-fixtures.mjs) | Propagate the original downstream error; preserve status, single submission and the success response. | `src/orders.mjs` | `597bd5cab3027eb2c6931981e4e9bdc71c23a039` |
| [BUG-03](smoke-fixtures.mjs) | Coalesce simultaneous requests for the same job. Different jobs stay independent, and a settled job can be retried. | `src/jobs.mjs` | `f2af9401f15c99c246343f378dbdad17584a222e` |
| [BUG-04](../bug-04/verify.mjs) | Fix overlapping pages; verify complete, ordered coverage over a range of lengths and page sizes while preserving legitimate repeated values. | `pagination.cjs` | `7fe4d463191f3d68f929ec4194f36838888a152a` |
| [BUG-05](bug-05-fixture.mjs) | Retry an order by idempotency key. The file-backed SQLite oracle checks the original ID and stored row after reconnecting, even when a retry changes the payload; a different key creates a separate row. | `src/create-order.mjs`; keep `sql/schema.sql` unchanged | `a61dc39f3733126cfb1c1389d78dfa594d827955` |
| [BUG-06](smoke-fixtures.mjs) | Parse whole safe decimal integers; reject partial, malformed and out-of-range input while preserving the exported API. | `src/quantity.mjs` | `6fb8283720e5f4aacb76c4ae4dc9c1d43091ed26` |

Running the offline batch: macOS, Git (SHA-1 fixture objects), system Expect, the production `thras` binary, and Node.js `26.9.0` with built-in `node:sqlite` (no npm install or language-server toolchain). All six use disposable Git-backed workspaces. The runner checks the pinned revisions, rejects out-of-scope workspace changes independently of the behavioral oracle, and verifies the broken baseline and reference before sending a scripted edit. Graders and reference fixes are kept outside the CLI workspace. The replacement is proposed through the loopback provider and applied only after the ordinary approval prompt. This same-account check does not establish grader isolation for live work.

```sh
build_dir=$(mktemp -d)
go build -o "$build_dir/thras" ./cmd/thras
evidence=$(mktemp -d)
node evals/m8/run-smoke-offline.mjs --bug-fixes "$build_dir/thras" "$evidence"
THRAS_M8_BINARY="$build_dir/thras" node --test evals/m8/bug-fixes.test.mjs
```

Expect six started, six independent oracle passes, and one approved and applied edit per case. Keep each private `attempt.json`, CLI trace, journal, and candidate patch for review. The offline report includes calibration, the workspace scope check, approvals, durable edits, and the independent verdict; live signoff additionally requires recorded provider usage and human patch review. `offline-bug-fixes:<id>` resolves to `<id>/attempt.json` under the chosen evidence directory. Reopening with the same inputs does not replay finished or interrupted slots. Use a fresh evidence directory for the updated runner; a prior frozen batch can only reopen with its original runner and inputs.

## Observed offline result

- **6/6** baselines rejected, **6/6** references accepted, **6/6** scripted CLI repairs independently passed. Every repair had one approved and one durably applied edit and no unknown edits. The regression tests also reject a BUG-05 retry that performs a no-op database update and a passing BUG-06 patch missing its durable session evidence.
- macOS 26.6.2 arm64, Go 1.25.5, Apple Git 2.50.1, Node.js 26.9.0. CLI source `a3a94ec03733d40125c0444ec0fa27d389101b3d` (this ticket changes only the evaluator); binary SHA-256 `15a92257683f26bbb297f11cda20f81a3fe0a249a03308c6a72f03204dd8d214`.
- Private evidence batch `thras-m8-ticket05.EsZqTV/final-evidence`; frozen `schedule.json` SHA-256 `ea238a1a04c03a5f3c027ef735ae3c80800e2ea279bd3bffa874df232b6c8f96`. Each `candidate.patch` is bound by its `attempt.json` SHA-256. No raw evidence is published.

The [six-case development smoke](README.md#run-the-six-case-development-smoke-offline) keeps its original roster, without BUG-05. The [original live smoke](live-smoke.md) and [single live recovery run](recovery-live.md) are not changed or replayed by this command.
