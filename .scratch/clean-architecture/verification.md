# Final shared-core verification — ticket 12

Status: **final two-axis review complete**, with an **unresolved intermittent M6 crash-fixture early exit** described below. Standards: 0 findings; specification: 0 confirmed findings, with that caveat. Passing reruns do not establish its cause or resolution. This is **preparation for M9, not TUI acceptance**.

## Original candidate and environment

- Original production/test candidate: `9d30b5f05bb4250d67b14e18843b77dbf73f0f8a` (includes the all-source guard commit `28c3e7b`, cherry-picked from the independent guard worker's `d4fa8f4`). Documentation/evidence follows in a separate commit.
- Worktree `/tmp/thras-clean-architecture-12`, branch `refactor/clean-architecture-12`. Integration `refactor/clean-architecture` was `0b2d8c7`; `git merge refactor/clean-architecture` reported **Already up to date** before the pinned runs.
- Go **1.25.5**, **darwin/arm64**, Darwin **25.6.0**. Commands in the original retained runs below ran through `rtk proxy sh -c` from that worktree.
- No live inference, private M8 evaluation, real external push/PR, TUI or M9 acceptance. `evals/m8/gpt-review` ran only its ordinary deterministic Go tests. Git/HTTP/process fixtures are disposable local fixtures.

## Integrated final review and diagnostic closeout

### Independent review results

Both fresh reviews assessed baseline `815760ae0c63d65bda5cae8b2a7cca51e3145b6b` through integrated candidate `e3d0a66a999c0c8d8aad8c1c1df6ae2ee729c475`:

- **Standards:** 0 findings (review job `job_mx03qkow_12`).
- **Specification:** 0 confirmed findings, **1 unresolved verification caveat** (review job `job_mx03qu1w_13`): the first integrated full suite failed in `TestM6CommitDoesNotReplayRecordedStart`. Review results are supplied by the maintainer; no separate review-report file/checksum was retained.

### Integrated first failure and retries — not an all-green history

At `e3d0a66`, the first integrated full run **FAILED** after 279.347s in `cmd/thras`: `m6_commit_test.go:217: CLI did not reach the pre-result stop: pid 4077, status 0x100, error <nil>`. The child exited 1 before the intended stop preceding `gate.finished`. Its stdout/stderr were not captured, so the cause cannot be diagnosed from that log. Three focused repetitions then **PASSED** (26.314s total), and a full retry **PASSED** (CLI 282.054s), with **no code change** between failure and retries. These passes do not explain the first failure.

The maintainer reported the retry command as `rtk proxy go test ./... -count=1 -timeout=300s`, with `THRAS_M7_DEADLINE=1 THRAS_TEST_M2_DEADLINE=1` enabled. Retained integrated logs contain results but no invocation headers: the first-run command and exact focused/guard/TS-01 invocation flags are not recoverable from these logs and are not reconstructed here. The focused log names exactly `TestM6CommitDoesNotReplayRecordedStart` three times; the guards log records 18 top-level passes; the TS-01 log explicitly skips for missing `THRAS_TS01_TOOLCHAIN`.

Retained integrated logs (SHA-256):

| `/tmp/` log | SHA-256 |
|---|---|
| `thras-clean-architecture-12-integrated-e3d0a66-full.log` — FAIL | `cac27f3bee60276ac53345322840b8c82a12618f0de5451582010b6de40d1128` |
| `thras-clean-architecture-12-integrated-e3d0a66-m6-recheck.log` — 3 PASS | `93a9cfb3ace34d3dc4481328cde1b188c442d3ad5f80761cf2fa2861877fcb49` |
| `thras-clean-architecture-12-integrated-e3d0a66-full-retry.log` — PASS | `95f6cf1ca0619bbcf785ffa8868f94c6c9cad61e2b4aaabbe35ddf21f9456240` |
| `thras-clean-architecture-12-integrated-e3d0a66-guards.log` — PASS | `ffd828b2f67065a9e5b77c2d2f72d887eef7d3cc700228584584510fc7ff6d44` |
| `thras-clean-architecture-12-integrated-e3d0a66-ts01.log` — SKIP | `51d85a8a9d2a48537c335346ced4f403317c4c70193c2ec2896490fcf5586443` |

### Small diagnostic-only change and fresh verification

Worked only in `/tmp/thras-clean-architecture-review-fixes`, branch `refactor/clean-architecture-review-fixes`, from `e3d0a66`. Read diagnosing-bugs and TDD guidance, glossary, relevant ADR and crash-fixture sources. The user-approved seam remains the existing CLI crash/unknown/no-replay fixture. Before changing it, 10 focused repetitions **PASSED**; the original failure was **not reproduced**. Therefore no root-cause hypothesis or production fix is claimed.

Commit `8dc7c9ab67a64d8624ffcfc56594904bfee933bd` changes only the test: capture the actual child stdout/stderr and print them on failure after killing/waiting for any uncollected child, draining the output before reading it. The exact-stop, killed-child, published-commit, unknown-outcome and no-replay assertions remain unchanged. No retries, timeout increases or production changes were added.

Diagnostic sensitivity check: temporarily replace the test-only overlay's stop with writes of distinct stdout/stderr markers and `os.Exit(1)`. Before capture, the stop assertion failed with status `0x100` and neither marker; after capture, it **still failed** with status `0x100`, now showing both markers. This deliberately injected failure validates diagnostics, **not reproduction of the original cause**. The injection was removed before committing. No probe remains.

Commands below ran via `rtk proxy sh -c` from the closeout worktree; each focused invocation is a repeated test, not a retry-until-pass wrapper:

```sh
# Baseline e3d0a66 and diagnostic candidate 8dc7c9a, separately:
go test ./cmd/thras -run '^TestM6CommitDoesNotReplayRecordedStart$' -count=10 -v -timeout=300s
# Temporary injected early exit, before/after capture; both intentionally FAIL:
go test ./cmd/thras -run '^TestM6CommitDoesNotReplayRecordedStart$' -count=1 -v -timeout=60s
# Final test candidate, injection removed:
go test ./... -json -count=1 -timeout=300s
go test ./cmd/thras -race -run '^TestM6CommitDoesNotReplayRecordedStart$' -count=1 -v -timeout=120s
```

- Baseline focused: **10 PASS**, 75.684s; candidate focused: **10 PASS**, 76.231s. Neither reproduces or resolves the original early exit.
- Fresh full suite on `8dc7c9a`: **261 top-level PASS, zero failures**, CLI 167.122s, app 7.868s, sessionruntime 20.529s; all packages passed or had no tests. Default skips are exactly `TestCodeModeStopsWhileAwaitingApproval/timed_out`, `TestDelegatedExplorerDeadline`, and `TestM4TS01IndependentGate`. The two opt-in deadlines passed separately in the earlier explicit run below; they were not enabled in this new full run. **TS-01 remains unverified because `THRAS_TS01_TOOLCHAIN` is not provisioned**, not a passing gate.
- Fresh focused race: **PASS**, CLI 15.758s, no race report. Darwin linker emitted an `LC_DYSYMTAB` warning; retained in the raw log.
- `git merge refactor/clean-architecture` before these final candidate runs: **Already up to date**, integration `e3d0a66`. Documentation closeout follows separately. Original 29 acceptance criteria and both M9 acceptance texts are unchanged; no live/private M8, external push/PR or TUI acceptance was run.

Fresh logs (all under `/tmp/`, SHA-256):

| Log | SHA-256 |
|---|---|
| `thras-clean-architecture-review-fixes-m6-baseline-count10.log` | `48b399e577b021119c5fa8a06fc206d15f4bd583dfbc90ea711305e5682e7c86` |
| `thras-clean-architecture-review-fixes-diagnostics-before.log` | `36c5366cdfe487b800923cb29a478c59ad00470e46010bcc6cf0a36105a926eb` |
| `thras-clean-architecture-review-fixes-diagnostics-after.log` | `758e27b5e2b9d6d30ebad7562869bcf16f6b577ed71640ea22ab234f53acfa71` |
| `thras-clean-architecture-review-fixes-m6-count10.log` | `f4a8ac21929b48f7639b6ced42e84ea5dedabd2e1f04aa4da5e700f96f242aaa` |
| `thras-clean-architecture-review-fixes-full.json` | `4c7a8eafee6f0f4ac205abf9da2893b349a9fa8471786b51480d20ae550cbced` |
| `thras-clean-architecture-review-fixes-m6-race.log` | `088c0788b69907547371cc585162fb3d500a2275d445d68fd74c6b8a21d8f872` |

## Actual ownership

- `usecase/session/delegate.go`: request/admission validation, two-reader-or-one-writer batches, four-child admission cap, 45-second deadline, three model responses, six shared direct/nested tool calls, 512 output-token reserve, child lifecycle, scope/lease intent, route preparation/redaction, receipt/outcome classification and same-task completed-writer review. Uses existing journal/workspace/review/evidence ports plus the consumer-owned `DelegatedWorkspace` binding/lease capability. Missing child capabilities yield a recorded failed child, not an assertion panic.
- `usecase/session/manual_compaction.go`: manual pinned-session open/close and cancellation sentinel, reusing the existing compaction algorithm. Workflow calls inward `Open` directly. Removed `WorkflowDependencies.OpenSession`, all session extensions, concrete app Session attachment/assertions, `session_legacy.go`, and the unused app model hook wrapper. App session and other compatibility contracts are inward aliases and single forwarding calls only; workspace-mode constants now name domain values.
- `usecase/toolbroker`: shared scope/advertisement/dispatch/Git-startup restrictions, sensitive-edit boundary policy, Code Mode saved-script/receipt/nested scheduling/budget/outcome coordination, hook sequence, planning-only dispatch and pinned-input consistency. Concrete action preparation, secure live paths/postimages, physical leases, subprocess/network/filesystem work, verified worker isolation/IPC/hard protocol bounds and durable append stay in infrastructure. The worker port runs only isolated JavaScript; the prepare port returns concrete prepared actions, not an alternative session/turn/coordinator callback.
- `agent.ExecutePreparedAction` is unchanged and remains the direct/nested action execution order: request before prompt, decision/start before effect, result afterward. No effects are replayed. The eight executable CLI capabilities remain **Session, Providers, Resources, Delegation, Inspection, Workspace, LSP, MCP**.
- All production `.go` source under `internal/` and `cmd/` is AST-walked, irrespective of host build constraints/platform suffixes. App has the same inward/I/O rules as usecase; unclassified internal roots fail; only exact `cmd/thras` is the composition root. Terminal-only unix imports are narrowly scoped. Whole-app forwarding/type-alias enforcement and targeted coordinator ownership checks supplement imports. Synthetic negative fixtures verify app/outward aliases, unknown roots, domain/external, usecase/outward and OS execution, tagged/platform-only files and presentation bypasses; positive fixtures cover inward contracts and executable wiring.

## Retained runs

### Full default deterministic suite — PASS

```sh
go test ./... -json -count=1 -timeout=300s
```

**261 top-level tests passed, zero failures**. CLI 177.107s; app 12.565s; broker 3.950s; sessionruntime 19.954s; architecture 2.203s. All packages passed or had no tests. Raw local log: `/tmp/thras-clean-architecture-12-final-full.json`, SHA-256 `b05e35d0351aa1b66a1bf9cf4984149469ea7aca404a20a2a67bdbfb4814e3b3`.

Default opt-in skips are exactly `TestDelegatedExplorerDeadline`, `TestM4TS01IndependentGate`, and subtest `TestCodeModeStopsWhileAwaitingApproval/timed_out`. The two deadline skips were then **explicitly enabled and passed** below. The independent TS-01 toolchain gate remains skipped because `THRAS_TS01_TOOLCHAIN` was not provisioned; it is not claimed. Ordinary real-LSP/cancellation/process tests did run in the full suite.

### Explicit long deadline gates — PASS, no skips

```sh
THRAS_M7_DEADLINE=1 THRAS_TEST_M2_DEADLINE=1 go test ./cmd/thras -run '^(TestDelegatedExplorerDeadline|TestCodeModeStopsWhileAwaitingApproval)$' -json -count=1 -timeout=180s
```

`TestCodeModeStopsWhileAwaitingApproval` passed all four subtests: cancelled, **timed_out (60.17s)**, failed and approval_required. `TestDelegatedExplorerDeadline` passed (**45.14s**); package 106.964s. Raw local log `/tmp/thras-clean-architecture-12-deadlines.json`.

### Relevant race-enabled gates — PASS

```sh
go test ./internal/app ./internal/infrastructure/broker ./cmd/thras -race -run '^(TestSessionAPIWithoutTerminal|TestSessionAPICancelsActiveCheckWithoutTerminal|TestSessionAPIDelegationWithIndependentPorts|TestSessionAPIAcceptsIndependentLifecyclePorts|TestDelegatedExplorersOverlapAndRespectAdmissionCap|TestDelegatedWriterWaitsBehindReaders|TestDelegatedExplorerStopNeverReplays|TestDelegatedWriterCrashPreservesUnknownEdit|TestDelegatedWriter.*|TestDelegatedReviewerUsesOnlyPinnedWriterEvidence|TestCodeModeStopsWhileAwaitingApproval|TestMCPAPICancelledReplacementKeepsReviewedConnection|TestToolHooksCannotAuthorizeOrReplayAnEdit)$' -json -count=1 -timeout=180s
```

**15 top-level tests passed, zero failures/race reports** (CLI 83.742s, app 3.765s, broker 2.399s). Includes independent-CLI writer lease serialization, writer Code Mode scope, parallel reader overlap, waiting writer, cancellation, writer crash/unknown, reviewer evidence, active check stop and hook non-authorization. The real 60-second Code Mode subtest was skipped in this race selection and passed without race in the explicit run above. CLI process fixtures launch the same race-enabled test executable. Raw local log `/tmp/thras-clean-architecture-12-race.json`, SHA-256 `599424489586e6a96de29620c09ccc1747a64e9ea9c4febe5ae047b3428b3a5e`.

## Scenario evidence (all included in pinned full suite)

| Scenario | Observable assertions and source |
|---|---|
| Public session independent of terminal | [session API](../../internal/app/session_api_test.go): typed streaming, exact per-action approval/denial, actual workspace edits, cancellation, unknown outcomes and resume without replay. |
| Replaceable consumer ports | [independent adapters](../../internal/app/session_ports_test.go): non-sessionruntime journal/workspace implementations open through the actual app API; delegated children execute through the same inward coordinator, hold/release the selected lease, retain output budget/no recursion, and missing scope/lease returns a recorded failure. No concrete assertion bridge. |
| Stop active work | [active-check cancellation](../../internal/app/session_check_test.go): waits for a real running subprocess lock, cancels, verifies stopped/cancelled receipts, released lock and no unknown after reopening. Session-open worktree lease cancellation also passes. |
| Recovery and legacy | [resume](../../internal/app/session_resume_test.go): drift refused before append, repeated unknown call ID refused without effects. [CLI legacy fixture](../../cmd/thras/legacy_journal_test.go): v1 journal from `6cc97b1`, pinned route and unchanged historical prefix with new records appended. |
| Workflow gates | [terminal-free workflow](../../internal/app/ticket_workflow_test.go) and existing CLI M6 fixtures: dependency order, pending QA survives reopen, interrupted attempt cannot replay, approved-plan routing, separate reviewed commit consent. |
| Delegation | [parallel/readers](../../cmd/thras/delegate_parallel_test.go), [writer/reviewer](../../cmd/thras/delegate_writer_test.go), [crash unknown](../../cmd/thras/m7_gate_test.go): real concurrency, full-run exclusivity, exact paths/sensitive refusal, independent direct/nested edit approval, parent/task-bound review, tool/model/admission/deadline bounds, stop/lease release and unknown/no-replay. |
| Broker and Code Mode | Existing CLI Code Mode/BUG-04, check-log, fallback/isolation, saved-script, 25-call/result bounds, approval and hooks fixtures pass unchanged through the extracted policy; nested results retain completed/denied/unknown distinctions. |
| Git and remaining capabilities | Existing commit/push/manual PR fixtures, context/compaction/handoff/trace, provider/account/catalog/probe, resources/preferences/memory, LSP and MCP suites all pass. Publication uses only disposable local fixtures. |
| Architecture enforcement | [all-source guard](../../internal/package_boundaries_test.go), [sensitivity fixtures](../../internal/package_boundaries_guard_test.go), [whole-app ownership guard](../../internal/final_orchestration_test.go), plus all original targeted guards pass. |

## Red/green and failure review

1. New independent lifecycle test first failed with the exact original `app.Open` panic: `session.Journal is *app_test.portableJournal, not *sessionruntime.Journal`. Removing the bridge and moving delegated orchestration inward made it pass. Both supported and missing-child-capability cases then pass through the public API without production adapters.
2. Deliberately raised `childOutput` from 512 to 1024. `TestSessionAPIDelegationWithIndependentPorts/true` failed with `child lease/budget: true false 1024`. Restored 512; final suites pass. No mutation remains.
3. The independently authored all-source guard was red against baseline on the seven remaining app-to-infrastructure edges; its sensitivity fixtures pass. The completed candidate makes actual-source and whole-app ownership checks green without exemptions for app, unknown roots or build tags.
4. First full migration run found `TestDocsDisabledAndInvalidArgsCannotStart` panicking because extracted dispatch eagerly asked `GitBacked` even for an unrelated tool on the deliberately empty workspace fixture. Restored the original lazy Git lookup only for Git-restricted tool names. Broker tests and final full suite pass. The earlier failing log `/tmp/thras-clean-architecture-12-full.json` is not presented as a passing run.
5. Shared graph was absent in the worktree; the existing shared graph (794 nodes) has no current delegation/prepared-action/legacy/toolbroker nodes. Audit/recon findings were checked against source, not treated as current certification. The external audit predates ticket 06; final candidate includes and reruns its reviewed Git migration.

## Remaining limits

Final two-axis code review is complete with zero standards findings and zero confirmed specification findings, but the original integrated M6 crash-fixture early exit remains **unresolved**. The new diagnostics improve the next failure's evidence; passing repetitions and full suites are not a root-cause fix. All original acceptance text is preserved. No glossary/domain meaning or persisted/CLI format changed. Real intended-macOS TUI acceptance **M9-AC-01/02 remains pending**, as does any pilot authorization. The unprovisioned independent TS-01 toolchain gate is not substituted by the offline core tests.
