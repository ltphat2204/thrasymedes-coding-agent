# 09: Delegation status

**What to build:** Cung cấp truy vấn trạng thái child session qua use case.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 09 — read-only status uses consumer-owned inspection ports and inward DTOs; executable supplies adapters. Delegation execution remains an explicit ticket-12 transition.

- [x] CLI giữ định dạng và exit code của delegation status.
- [x] Child bị gián đoạn được báo cáo theo dữ liệu ghi nhận, không suy diễn kết quả hoặc chạy lại công việc.

## Hiện trạng và phần còn lại (baseline trước ticket 09)

- **Đã có:** `DelegationStatus`/`WorkspaceDelegationStatus` trong [delegation API](../../../internal/app/delegate.go) đọc recorded outcomes, không resume child; [CLI](../../../internal/presentation/cli/cli.go) giữ rendering và exit-code mapping.
- **Còn thiếu:** đưa read-only inspection qua consumer-owned port thay concrete `session.InspectDelegation` và workspace identity I/O. Thay alias `DelegationReport` của infrastructure bằng inward-facing result; giữ unknown/interruption semantics. Không mở rộng delegation execution hoặc tự chạy lại child.
- **Kiểm chứng cần rerun:** [delegation CLI](../../../cmd/thras/delegate_test.go), [parallel explorer stop/no-replay](../../../cmd/thras/delegate_parallel_test.go), và `TestDelegatedWriterCrashPreservesUnknownEdit` trong [M7 gate](../../../cmd/thras/m7_gate_test.go). Xác nhận status phản ánh journal và không dispatch provider; chưa có rerun/signoff cho nhóm này.

## Comments

### Ticket 09 implementation and deterministic evidence

- Started clean at `c7fa2bf` in `/tmp/thras-clean-architecture-09`, branch `refactor/clean-architecture-09`. Read the working spec, tickets 09/01 (including transition Comments), ADR 0023, glossary, TDD guidance and reconnaissance notes. Queried the existing root Graphify graph first; it had no delegation-status symbols, so verified the localized seam against current source.
- [Read-side use case](../../../internal/usecase/delegation/status.go) owns workspace selection/identity verification through ticket-01 identity ports and a narrow `Inspect` function. `Report`, `Run` and `RequestUsage` are inward DTOs; domain scope/unknown values and existing inward `agent.Usage` are reused. No append, provider, recovery or execution capability is exposed.
- [Journal mapping](../../../internal/infrastructure/session/delegation_status.go) maps the existing inspection projection, including its private nested usage/run records, without changing persisted records, JSON tags, missing/null usage, empty request arrays, locks, interruption or unknown-outcome rules. [Runtime adapter](../../../internal/infrastructure/sessionruntime/delegation_status.go) reuses ticket-01 identity verification, including managed-worktree checks.
- [Application facade](../../../internal/app/delegation_status.go) has no infrastructure imports or concrete defaults. [Executable wiring](../../../cmd/thras/main.go) passes `sessionruntime.DelegationDependencies()` through `cli.RunOptions.Delegation`. CLI still owns JSON rendering and exit-code mapping.
- TDD RED: `go test ./internal/app -run '^TestDelegationStatusWithoutTerminalPreservesUnknown$' -count=1 -timeout=30s` failed to compile against the old facade (missing explicit dependencies/adapter constructor). GREEN after the boundary extraction and valid real-journal fixture setup. This [public terminal-free test](../../../internal/app/delegation_status_test.go) inspects an admitted writer with a recorded approved edit start and no result: running while locked, interrupted after closure, exact unknown edit preserved, known child usage retained and incomplete totals/cost not inferred. Repeated inspection leaves both journals byte-for-byte unchanged, preserves the workspace file and makes zero requests to the fixture provider.
- Import guard sensitivity: temporarily adding a concrete runtime import to the facade made `go test ./internal -run '^TestDelegationStatusBoundaries$' -count=1` FAIL. Removing the mutation made it PASS. The guard covers all delegation use-case files, the pure status facade, and prevents relocating the facade functions back into an unguarded app execution file. The existing package-layer check also covers `usecase/delegation`.
- [CLI contract regression](../../../cmd/thras/delegate_test.go): `TestDelegationStatusCLIContract` PASS for JSON success (0), invalid/non-opted-in sessions (1), usage errors (2), exact stderr and no provider request during inspection. Existing one-shot/usage/tool-budget tests PASS.
- Focused regression command PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-09 && go test ./internal ./internal/app ./cmd/thras -run "^(TestPackageBoundaries|TestDelegationStatusBoundaries|TestDelegationStatusWithoutTerminalPreservesUnknown|TestOneShotDelegation|TestDelegatedChildModelAndToolLimits|TestDelegatedExplorersOverlapAndRespectAdmissionCap|TestDelegatedWriterWaitsBehindReaders|TestDelegatedExplorerDeadline|TestDelegatedExplorerStopNeverReplays|TestDelegatedWriterCrashPreservesUnknownEdit)$" -v -count=1 -timeout=120s'
  ```
  Parallel explorer overlap/admission and writer/read ordering PASS; interrupt and kill stop/no-replay cases PASS; M7 writer-crash unknown edit and separately approved replacement writer PASS. `TestDelegatedExplorerDeadline` SKIPPED by its existing `THRAS_M7_DEADLINE=1` opt-in (real 45-second deadline), not claimed as verified here. The new CLI contract test was also run separately with the terminal-free fixture; both PASS.
- Full deterministic regression `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-09 && go test ./... -count=1 -timeout=240s'` PASS (CLI ~168s; app ~23s). `git diff --check` PASS. No live provider, private M8, real push/PR, TUI or M9 acceptance run; ordinary deterministic `evals/m8/gpt-review` Go tests are included only as package regressions.

### Integration synchronization

- Committed ticket/code/tests as `a78f377`, then merged integration `refactor/clean-architecture` at `f268a1d` (ticket 07). Resolved only CLI `RunOptions`/executable conflicts by retaining `Session`, `Providers` and the new `Delegation`; provider route/domain changes and guards were preserved. Tickets 03/08/10 were not yet on integration at this point and remain parallel, not claimed as merged.
- After resolution, reran the focused delegation/API/CLI/unknown/stop-no-replay/import suite and `TestStandaloneCustomCatalogAndProbe`: PASS. Full `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-09 && go test ./... -count=1 -timeout=240s'` PASS again (CLI ~163s, app ~21s), including the provider orchestration guard and all deterministic regressions. `git diff --check` PASS. No live/private/external acceptance activity was added.

### Explicit transition and wiring for concurrent tickets

- Ticket 12 still owns delegation **execution** migration: admission/budgets, parallel child sessions, scoped brokers, refresh/review and receipt orchestration remain in `app/delegate.go`/the session extension bridge, now explicitly commented. Ticket 09 neither migrates nor conceals this work and does not claim final whole-app dependency inversion.
- Keep other `cli.RunOptions` fields when merging (ticket 07 `Providers`, ticket 10 `Resources`, ticket 08 inspection capability). Add `Delegation delegation.Dependencies` and import `internal/usecase/delegation`; root literal supplies `Delegation: sessionruntime.DelegationDependencies()`. Dispatch is `app.DelegationStatus(args[2], options.Delegation)`. Non-terminal explicit-path callers use `app.WorkspaceDelegationStatus(path, id, dependencies)`; there is no fallback to concrete production adapters.
