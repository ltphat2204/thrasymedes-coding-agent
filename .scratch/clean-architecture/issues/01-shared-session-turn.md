# 01: Mở session và chạy turn qua core dùng chung

**What to build:** Chạy `thras run` qua ranh giới domain, use case, infrastructure và CLI presentation. Cho phép caller độc lập với terminal chạy cùng luồng.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 01 — session lifecycle, turn và route orchestration nằm trong use case với consumer-owned ports; executable inject concrete adapters. Các capability của ticket sau còn bridge chuyển tiếp được ghi rõ bên dưới.

- [x] CLI giữ flags, mặc định, exit code và output text/JSON/JSONL.
- [x] Caller độc lập nhận stream qua sự kiện có kiểu, trả lời approval và hủy turn qua context.
- [x] Luồng đi qua provider, Tool Broker và journal. Điểm vào `codemode-worker` vẫn hoạt động.

## Hiện trạng ban đầu (815760a)

Các ghi chú baseline dưới đây mô tả trước khi triển khai; kết quả sau khi chuyển boundary nằm trong Comments.

- **Đã có:** [Session API](../../../internal/app/session.go), [typed events](../../../internal/app/turn_event.go), agent loop và prepared-action policy dùng chung. Executable giữ signals, exit và `codemode-worker` trong [main](../../../cmd/thras/main.go).
- **Còn thiếu:** `Session` giữ `*session.Log`, `*broker.Workspace`; `Open` tự mở journal/broker và route (nay ở [usecase/session/route.go](../../../internal/usecase/session/route.go)) tự tạo provider. Chuyển lifecycle orchestration vào use case, định nghĩa outbound ports tại consumer, đưa adapter construction vào executable. Tách các kiểu public khỏi infrastructure và giữ mapping event/journal/CLI ở đúng boundary. Bao phủ orchestration này bằng import check ngay khi chuyển, không chỉ đổi tên package.
- **Kiểm chứng:** baseline đã PASS `TestSessionAPIWithoutTerminal` và `TestSessionOpenCancelsWhileWaitingForWorktreeLease` trong [session API tests](../../../internal/app/session_api_test.go), theo [lệnh baseline](../spec.md#verified-baseline-at-bb93dbb). Rerun sau khi chuyển, cùng [CLI run tests](../../../cmd/thras/run_test.go), [approval/edit tests](../../../cmd/thras/edit_test.go), [check cancellation](../../../cmd/thras/check_test.go), [Code Mode gate](../../../cmd/thras/code_mode_gate_test.go) và [import check](../../../internal/architecture_test.go). Giữ fixture kiểm tra executable worker thật khi đổi wiring.
- **Giới hạn bằng chứng:** cancellation terminal-free hiện kiểm tra model transport và session-open lease, chưa chứng minh dừng check subprocess đang chạy qua caller không terminal. Không tick các tiêu chí chỉ vì baseline xanh trước khi đổi boundary.

## Comments

### Ticket 01 implementation and deterministic evidence

- Worktree/branch verified clean before edits: `/tmp/thras-clean-architecture-01`, `refactor/clean-architecture-01`, HEAD and integration merge-base `815760ae0c63d65bda5cae8b2a7cca51e3145b6b`. Queried the root Graphify graph first; it was stale, so findings were checked against current source.
- [Use-case session](../../../internal/usecase/session/session.go) owns validation, open/resume/cleanup, pinned route/check comparisons, turn dispatch and outcome recording. [Route selection](../../../internal/usecase/session/route.go), ChatGPT refresh protection and context-budget policy depend on [consumer-owned ports](../../../internal/usecase/session/ports.go), not concrete adapters. No terminal, process launcher, OS file metadata or platform stat interpretation is imported by this core.
- [Domain values](../../../internal/domain/session/types.go) own the pure header closure, handoff, preferences and unknown outcomes; infrastructure aliases retain the existing persisted tags. [Session runtime adapters](../../../internal/infrastructure/sessionruntime/adapters.go) map OS identity to `WorkspaceIdentity` and persisted journal envelopes to use-case `Record` receipts. `TurnEvent` remains separate from both receipts and CLI wire output.
- [Executable wiring](../../../cmd/thras/main.go) selects adapters explicitly and passes them through CLI run/resume and nested review/compaction/workflow opens. Signals, final exit and `codemode-worker` remain at the executable. Direct and nested tool calls still use the existing broker and common prepared-action policy; no second executor, generic repository, event bus or DI framework was added.
- TDD/import seam: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-01 && go test ./internal -run TestSessionOrchestrationBoundaries -count=1'` first FAILED on old concrete imports/missing use-case core; after extraction it PASSED. `TestPackageBoundaries` checks every `usecase/session` file; the explicit facade check also covers `app/session.go`, and session imports of OS/process/stat packages are rejected.
- TDD/cancellation seam: new [terminal-free active-check test](../../../internal/app/session_check_test.go) waits for a real subprocess to hold an OS lock before cancelling. With context propagation deliberately disabled at the migrated turn dispatch, `go test ./internal/app -run '^TestSessionAPICancelsActiveCheckWithoutTerminal$' -count=1 -timeout=30s` FAILED after ~8s; restoring the caller context made it PASS (~0.06s). The test checks typed `cancelled` check evidence, a stopped turn, released process lock, and a known outcome after reopen. This is additional evidence beyond model-transport and session-open cancellation.
- After migration, the deterministic baseline command PASSED for `TestPackageBoundaries`, `TestSessionOrchestrationBoundaries`, `TestSessionAPIWithoutTerminal`, `TestSessionAPICancelsActiveCheckWithoutTerminal`, `TestSessionOpenCancelsWhileWaitingForWorktreeLease`, `TestTicketWorkflowAPIWaitsForQAAndResumesInDependencyOrder`, `TestTicketWorkflowAPIDoesNotReplayIncompleteAttempt`, `TestResumeRouteReusesApprovedPlanWorkflow`, and `TestCLIReadsAndResumesLegacyJournal` with `go test ./internal ./internal/app ./cmd/thras -run "^(TestPackageBoundaries|TestSessionOrchestrationBoundaries|TestSessionAPIWithoutTerminal|TestSessionAPICancelsActiveCheckWithoutTerminal|TestSessionOpenCancelsWhileWaitingForWorktreeLease|TestTicketWorkflowAPIWaitsForQAAndResumesInDependencyOrder|TestTicketWorkflowAPIDoesNotReplayIncompleteAttempt|TestResumeRouteReusesApprovedPlanWorkflow|TestCLIReadsAndResumesLegacyJournal)$" -count=1 -timeout=90s`, executed through `rtk proxy sh -c` in this worktree.
- Final focused command (all PASS, no skips):
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-01 && go test ./internal ./internal/app ./cmd/thras -run "^(TestPackageBoundaries|TestSessionOrchestrationBoundaries|TestSessionAPIWithoutTerminal|TestSessionAPICancelsActiveCheckWithoutTerminal|TestSessionOpenCancelsWhileWaitingForWorktreeLease|TestM2BUG04IndependentGate|TestCodeModeWorkerAfterNativeProviderDNS|TestCodeModeUnverifiedKeepsDirectTools|TestCLIReadsAndResumesLegacyJournal)$" -v -count=1 -timeout=90s'
  ```
  BUG-04 independent verifier PASS with nested outcomes `[completed completed failed denied completed]`; real worker-after-native-DNS fixture PASS; legacy journal read/resume PASS.
- Final full deterministic regression: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-01 && go test ./... -count=1 -timeout=240s'` PASSED every package (CLI ~191s, app ~21s). This includes all existing run, flags/default/output/exit, approval/edit, check cancellation and Code Mode process fixtures named above. No live provider calls, real pushes/PR creation, private M8 run or M9 acceptance was performed; `evals/m8/gpt-review` here is only its ordinary deterministic Go tests.
- Integration synchronization: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-01 && git merge refactor/clean-architecture'` reported `Already up to date.`; focused and full tests above ran afterward. `git diff --check` also PASS.

### Explicit transition guidance (not completion of later tickets)

- Tickets 02/03/10: [app/session_legacy.go](../../../internal/app/session_legacy.go) and `core.Extensions` explicitly bridge existing planning/guidance/compaction/delegation to the single core state. Legacy methods still access concrete journal/broker handles there; do not treat all of `app` as migrated. Move each capability's orchestration inward and replace its bridge with consumer-owned ports, rather than putting orchestration into `sessionruntime`. Reuse `Journal`, `WorkspaceIdentity`, and existing capability interfaces; avoid expanding one universal workspace/repository port.
- Ticket 07: `core.CustomRoutes` reuses the existing provider alias/config selection implementation via `sessionruntime.customRoutes`. Those pure alias rules and remaining management/probe construction in `app/probe.go` still need inward ownership/wiring; session route orchestration itself no longer constructs providers. Reuse the existing refresh-time secret-protection callback.
- Tickets 08/12: compaction orchestration remains in existing `infrastructure/session.Log.Compact` behind the explicit extension; agent-bearing DTOs belong in use case, not domain. Ticket 09 is read-side: execution orchestration in `app/delegate.go` is still a declared transition for final coverage, not silently completed here. No later-ticket acceptance checkbox was changed.
