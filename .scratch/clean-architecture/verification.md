# Final shared-core verification — ticket 12

Status: deterministic verification complete; maintainer final review pending. This is **preparation for M9, not TUI acceptance**.

## Candidate and environment

- Production/test candidate: `9d30b5f05bb4250d67b14e18843b77dbf73f0f8a` (includes the all-source guard commit `28c3e7b`, cherry-picked from the independent guard worker's `d4fa8f4`). Documentation/evidence follows in a separate commit.
- Worktree `/tmp/thras-clean-architecture-12`, branch `refactor/clean-architecture-12`. Integration `refactor/clean-architecture` was `0b2d8c7`; `git merge refactor/clean-architecture` reported **Already up to date** before the pinned runs.
- Go **1.25.5**, **darwin/arm64**, Darwin **25.6.0**. Commands below ran through `rtk proxy sh -c` from that worktree.
- No live inference, private M8 evaluation, real external push/PR, TUI or M9 acceptance. `evals/m8/gpt-review` ran only its ordinary deterministic Go tests. Git/HTTP/process fixtures are disposable local fixtures.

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

Maintainer final two-axis code review may assign fixes. All original acceptance text is preserved. No glossary/domain meaning or persisted/CLI format changed. Real intended-macOS TUI acceptance **M9-AC-01/02 remains pending**, as does any pilot authorization. The unprovisioned independent TS-01 toolchain gate is not substituted by the offline core tests.
