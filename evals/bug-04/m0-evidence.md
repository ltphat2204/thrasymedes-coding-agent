# M0 acceptance evidence — BUG-04

**Result:** deterministic verification passed; live acceptance was not run and remains open. See [ticket 06](../../.scratch/m0-cli-and-agent-loop/issues/06-verify-live-bug-04.md) and the [live runbook](live-m0.md).

## Deterministic verification

- Harness and eval suite revision: `cb0f34c6530c3deaea800216ed73fffa0d854f0d`. Verified 2026-11-19, 14:39 UTC, on macOS 26.6.2 arm64, Go 1.25.5, Node v26.9.0, and Git 2.50.1. No package installation or package manager.
- Fixture: BUG-04 v1, starting revision `7fe4d463191f3d68f929ec4194f36838888a152a`. The pinned baseline fails `node --test` on the overlap and fails the independent verifier. The reference fix passes both. The verifier also rejects altered tests, added paths, incorrect boundaries, and dropped repeated input values.
- `go test -json -count=1 -timeout=110s ./...`: **65 passed, 0 failed, 0 skipped** (26.82 s for the CLI package). `go test -race -count=1 -timeout=120s ./...`, `go vet ./...`, and `git diff --check main...HEAD` passed. `node --test evals/bug-04/regression.test.mjs`: **7 passed** (2.19 s).

### Full CLI flow with a scripted Responses endpoint

| Observation | Result |
|---|---|
| Model transport | Local scripted OpenAI Responses endpoint; no live model or account, no external requests |
| Task and tools | 5 scripted requests: 4 initial task requests and 1 follow-up; 3 completed tools (read, edit, project check); no compaction |
| Approval outcomes | 2 explicit affirmative responses via the test PTY; 0 refusals in this scenario |
| Project check and verifier | Approved `node --test`: exit 0, 2 tests passed. Independent verifier outside the agent workspace: passed |
| Patch scope | `pagination.cjs` only; tests unchanged |
| Resume | Same session and recorded check result available; 0 tool starts or new approvals; contents unchanged |
| Measured phase time | CLI turn 823 ms (including scripted approvals); verifier 60 ms; CLI resume 32 ms |
| Usage and cost | Provider-reported usage unknown; no paid API calls, so no provider charges |

The deterministic suite separately checks denial, unattended refusals, cancellation, stale edits, interrupted actions, and non-replay of prior file and process effects. Test transcripts are not committed.

## Failure review and live gate

- **Expected fixture failure:** the pinned baseline overlaps page boundaries, not a setup failure. The scripted repair corrects the offset and passes the separate oracle. This validates the CLI flow, not live model performance.
- **Standards review:** moved action approval and tracing into the broker, session/turn orchestration into the app service, and instruction construction out of the provider. Clarified M0 recovery behavior and kept JSONL errors distinct from persisted task events.
- **Spec review:** added credential binding and escaped-argument checks, terminal-safe output, cancellation through output draining, safe restoration of partial tool batches, HTTP error fallback, and structured session status. Regression tests passed after the fixes.
- **Live preflight blocked:** no explicit authorization for a paid attempt was given, and `OPENAI_API_KEY` was not set. No live session or attempt ID exists. Live verifier outcome, elapsed time, model/tool calls, usage, cost, approvals, and patch scope were not measured. **M0-AC-01 and the M0 exit gate remain open**; the live resume and evidence portions of M0-AC-02 and M0-AC-03 are also pending. Follow the [live runbook](live-m0.md) once both prerequisites are available.
