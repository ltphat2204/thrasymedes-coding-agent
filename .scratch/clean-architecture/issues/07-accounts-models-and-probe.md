# 07: Accounts, model catalog và probe

**What to build:** Cung cấp các thao tác quản lý account, liệt kê model và probe qua use case.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 07 — management/catalog/probe orchestration và pure custom route selection nằm trong use case qua consumer-owned ports; executable inject config/credential/OAuth/transport adapters.

- [x] Giữ cách chọn account, endpoint và model route, cùng output và lỗi CLI hiện tại.
- [x] Kiểm thử các luồng bằng transport xác định, gồm route hợp lệ và lỗi provider.

## Hiện trạng ban đầu và phần còn lại (16457ad)

- **Đã có:** [provider management](../../../internal/app/provider_management.go) và [probe](../../../internal/app/probe.go) dùng chung; transport/browser được truyền từ caller. Probe kiểm tra synthetic tool request mà không thực thi tool.
- **Còn thiếu:** đặt management/catalog/probe orchestration sau consumer-owned ports cho provider services và config/credential storage, nối với route ports từ 01. App vẫn gọi concrete `infrastructure/provider` và model constructors; chỉ inject HTTP transport chưa đủ dependency inversion. Giữ account selection, pinned endpoint/model, refresh và no-fallback behavior; không thêm provider mới.
- **Kiểm chứng cần rerun:** `TestStandaloneCustomCatalogAndProbe` trong [management API tests](../../../internal/app/provider_management_test.go); [custom endpoint/catalog/probe](../../../cmd/thras/custom_test.go), [ChatGPT account/catalog](../../../cmd/thras/chatgpt_test.go) và [registration/refresh/logout](../../../cmd/thras/chatgpt_lifecycle_test.go) process regressions. Dùng deterministic transport, gồm HTTP/provider failures và route không hợp lệ; chưa có kết quả rerun cho nhóm này trong baseline reconciliation.

## Comments

### Ticket 07 implementation and deterministic evidence

- Branch/worktree verified clean before edits: `/tmp/thras-clean-architecture-07`, `refactor/clean-architecture-07`; HEAD and integration merge-base `16457ad1628389422c0ae1f6783a76bd20faa285`. Read ticket 01 Comments, ADR 0023, glossary, tracker/triage/TDD docs and reconnaissance; queried the stale root Graphify graph first and verified findings against source. No edits in the main worktree.
- [Provider management](../../../internal/usecase/provider/management.go) owns catalog dispatch and explicit custom account selection through consumer-owned account/catalog/config/model ports. [Probe](../../../internal/usecase/provider/probe.go) owns the single synthetic request, 20-second bound, exactly-one-empty-`probe`-call validation and no execution. It opens no session/workspace/broker. ChatGPT probe reuses ticket 01's `PlanProbeModel` route and refresh-protection seam.
- [Pure custom route rules](../../../internal/usecase/modelroute/routes.go) now own alias/default/ChatGPT-plan selection, unsupported round-robin refusal, explicit endpoint/catalog ambiguity, disabled accounts, trusted URL/origin identity, distinct credentials, model privacy and pinned-route comparison. Environment credential snapshots and trusted YAML/config ownership checks remain in infrastructure; `sessionruntime.customRoutes` only maps inward selections and binds concrete models. Old infrastructure selection methods and direct probe constructor were removed, not retained behind the route port.
- [Infrastructure provider bindings](../../../internal/infrastructure/provider/management_adapter.go) retain credential privacy, OAuth/browser, refresh synchronization and HTTP catalog/model plumbing. [Executable wiring](../../../cmd/thras/main.go) explicitly injects these services in `cli.RunOptions`; the app compatibility surface is only inward type aliases, with no adapter defaults. No second facade/engine, generic repository or DI framework was introduced.
- Approved TDD seams: shared application management/probe API with deterministic HTTP transport, existing CLI/process fixtures, and package import enforcement. `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-07 && go test ./internal -run "^TestProviderOrchestrationBoundaries$" -count=1'` first FAILED on concrete provider/sessionruntime imports and missing inward orchestration, then PASSED after extraction. The additive import check covers the migrated app surface plus all named use-case orchestration; package checks also reject OS/process/stat imports in the new provider/modelroute packages without weakening existing checks.
- The [shared API test](../../../internal/app/provider_management_test.go) now additionally rejects `null`, array, non-empty-object and multiple probe calls, and checks the request context's 20-second bound at the external transport seam. With that bound deliberately weakened to one hour, `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-07 && go test ./internal/app -run "^TestStandaloneCustomCatalogAndProbe$" -count=1 -timeout=30s'` FAILED on the bound assertion; restoring 20 seconds made the affected suite PASS. Existing valid-route, catalog HTTP 403 and invalid-endpoint/no-network assertions remain.
- Affected deterministic regression command (all PASS: internal ~0.8s, app ~0.7s, CLI ~31.8s):
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-07 && go test ./internal ./internal/app ./cmd/thras -run "^(TestProviderOrchestrationBoundaries|TestPackageBoundaries|TestSessionOrchestrationBoundaries|TestStandaloneCustomCatalogAndProbe|TestCustom.*|TestChatGPT.*|TestNamedChatGPT.*|TestMalformedAmbientCustomConfig.*|TestDirectCustomRoute.*|TestWorkspaceControlledHomeLink.*|TestChatSelectsExplicitCustomEndpointAndModel|TestLegacyRoundRobin.*|TestFormerPoolMember.*)$" -count=1 -timeout=180s'
  ```
  This reruns custom endpoint/catalog/probe/provider failures, trust/credential isolation/no-fallback, named/default/pinned routes, ChatGPT login/registration/explicit selection, fresh catalogs, plan inference, refresh/redaction/concurrency/logout and tool-probe lifecycle, including their process-entry fixtures.
- Full deterministic regression: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-07 && gofmt -w internal/architecture_test.go && go test ./... -count=1 -timeout=240s'` PASSED every package (CLI 180.638s, app 26.980s). `evals/m8/gpt-review` here is only its ordinary deterministic Go tests, not a private M8 run. No live provider calls, real pushes, private evaluations, TUI or M9 acceptance were performed.
- Coordinated unavoidable overlaps with concurrent 02/10: additive `cli.RunOptions` and management dispatch in `internal/presentation/cli/cli.go`, executable injection in `cmd/thras/main.go`, additive `internal/architecture_test.go` enforcement, and custom-route-only mappings in `internal/infrastructure/sessionruntime/adapters.go`. No chat/resume or guidance/memory orchestration was moved by this ticket. Integration synchronization and post-merge verification are recorded below before handoff.
