# 11: LSP và MCP

**What to build:** Chuyển thao tác LSP và MCP sang use case dùng chung.

**Blocked by:** [04 Workspace checks, edits, checkpoints và undo](04-workspace-tools-and-undo.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 11 — standalone LSP orchestration và MCP discovery/review/approval/save policy nằm inward, qua consumer-owned ports được wire tại executable. Agent LSP opt-in dùng inward session port; broker dispatch và reviewed MCP grant semantics giữ nguyên.

- [x] LSP và MCP giữ các kiểm tra trust cùng định dạng báo cáo CLI.
- [x] Tool calls vẫn đi qua Tool Broker. Kiểm thử kiểm tra quy tắc approval hiện hành với adapter tương ứng.

## Hiện trạng ban đầu và phần còn lại

Các ghi chú baseline dưới đây mô tả trước khi triển khai; evidence sau khi chuyển boundary nằm trong Comments.

- **Đã có:** [LSP API](../../../internal/app/lsp.go), [MCP list/load/revoke](../../../internal/app/mcp.go); agent calls đi qua broker và shared prepared-action policy. Giữ invocation-local LSP opt-in và reviewed MCP inventory.
- **Còn thiếu:** thay `codeintel` aliases trong public LSP contracts, inject workspace/code-intelligence adapter qua consumer-owned port. Tách MCP orchestration khỏi concrete broker/config/grant storage và transport construction; nối các adapters tại executable. Giữ validation, trust, per-call approval và cancellation; phân biệt standalone LSP inspection với agent tool dispatch, không thêm approval mới hoặc cho LSP chạy trong Code Mode.
- **Kiểm chứng cần rerun:** [LSP API opt-in](../../../internal/app/workspace_test.go), [standalone MCP API](../../../internal/app/mcp_test.go), [LSP scope/diagnostics/cancellation](../../../cmd/thras/lsp_test.go), [Code Mode refusal](../../../cmd/thras/lsp_codemode_test.go), [MCP review/list/revoke CLI](../../../cmd/thras/mcp_test.go), [HTTP inventory](../../../internal/infrastructure/broker/mcp_test.go) và [stdio bounds/cancellation](../../../internal/infrastructure/broker/mcp_stdio_test.go). Chưa có rerun/signoff cho nhóm này trong baseline reconciliation.

## Comments

### Recovery and inward boundaries

- Recovered the existing dirty `/tmp/thras-clean-architecture-11`, branch `refactor/clean-architecture-11`, base `9ef3df2`. Preserved all prior worker edits and untracked implementation; no reset, discard, replacement worktree or rebuild. Read AGENTS, tracker/triage/domain conventions, spec, tickets 11/04 Comments, ADR 0023, GLOSSARY, TDD/tests/mocking and `/tmp/thras-clean-architecture-recon.md`. Queried the main worktree's stale Graphify graph first: no current LSP/MCP/codeintel implementation nodes; verified current source directly. Main confirmed ticket 05 owns review/diff, with only the known additive LSP dependency handoff overlapping `cli/workspace.go`. No main-worktree edits.
- [Standalone LSP use case](../../../internal/usecase/lsp/query.go) owns invocation-local opt-in, exact-directory resolution/identity/session inspection ordering, announcement before enable, cancellation checks, query and client lifetime. [Runtime adapter](../../../internal/infrastructure/sessionruntime/lsp.go) reuses existing exact-directory/identity/session verification and broker opening; no enclosing guidance workspace discovery and no journal authorization writes. [Code-intelligence values](../../../internal/domain/codeintel/query.go) now live inward with identical fields/tags; infrastructure aliases retain existing representation. Launcher trust, paths, protocol, bounds, diagnostics and process reap remain concrete adapters.
- Found and completed a genuine remaining leak in the recovered implementation: `app.Session.EnableLSP` still accessed its concrete broker. [Inward session opt-in](../../../internal/usecase/session/lsp.go) now calls the consumer-owned `Workspace.EnableTaskLSP` port; the app method is removed and promoted. Agent broker dispatch remains distinct from standalone inspection, with existing task restrictions and **no Code Mode LSP path**.
- [MCP use case](../../../internal/usecase/mcp/inventory.go) owns actual discovery → exact resolved configuration/inventory review → approval → save ordering, not a callback wrapping whole `MCP.Load`. The old adapter Load is removed. `Discover` performs bounded transport inventory and safe review preparation; `Save` only persists the reviewed grant. The use case refuses missing approval and checks cancellation before discovery, before prompting and after the decision. [MCP adapter composition](../../../internal/infrastructure/mcpadapter/inventory.go) preserves the enclosing user-selected workspace scope and protected credential checks. [Config/grant values](../../../internal/domain/mcp/grant.go) move inward without changing tags or persisted formats; no migration or glossary meaning changed.
- The baseline's phrase “per-call approval” above does **not** introduce another prompt: existing reviewed inventory grants already authorize direct/nested MCP calls without further prompts. Existing shared `agent.ExecutePreparedAction` remains the only execution policy. Runtime rechecks reviewed schema, current inventory and latest grant under the existing mutation lock before effects; revocation, config/inventory drift, bounded HTTP/stdio, credential stripping/redaction and cancellation/reap are preserved.
- [Executable](../../../cmd/thras/main.go) explicitly injects `RunOptions.LSP` and `.MCP`; all six existing **Session, Providers, Delegation, Resources, Inspection, Workspace** fields and their prior wiring remain intact. Presentation only forwards these capabilities and formats existing reports. `cli/workspace.go` overlap is exactly its additive LSP parameter and query dependency argument; no review/diff code was changed.

### TDD, sensitivity and deterministic evidence

- Approved seams: terminal-free public API, actual CLI and real protocol/process fixtures, plus package import boundaries. The inherited focused LSP/MCP suite already passed at recovery; that is not claimed as a newly observed red phase. Added [boundary guard](../../../internal/lsp_mcp_boundaries_test.go) extension first: `go test ./internal -run '^TestLSPOrchestrationBoundaries$' -count=1` FAILED on `app/lsp.go: agent LSP opt-in must be promoted from the inward session`. Added the inward session port/method and removed the shadow; guard plus ordinary agent-LSP and Code Mode refusal regressions PASS. The guard checks all LSP/MCP use-case production files, facades and the session opt-in for concrete/presentation/OS imports, and prevents an app opt-in shadow from returning.
- [New terminal-free real-LSP API test](../../../cmd/thras/lsp_api_test.go), `TestLSPAPIExactDirectoryAnnouncementAndCancellation`, queries from a nested current directory under an enclosing project/Git root, announces before launcher resolution and actual process launch, checks the scoped symbol result and reaped PID, and proves cancelled announcement and invalid workspace do not launch a server. Uses the existing real JSON-RPC process fixture, not an internal client mock. Sensitivity mutation moving `EnableLSP` before the callback FAILED with `TypeScript LSP unavailable` because the trusted launcher becomes available only during announcement. Restored original ordering; test PASS.
- [New terminal-free MCP API test](../../../internal/app/mcp_consent_test.go), `TestMCPAPICancelledReplacementKeepsReviewedConnection`, reviews real HTTP servers, cancels inside an otherwise-approved replacement review, verifies the original grant remains through List, then performs a real original-endpoint effect through `Session.Turn` with **nil per-call approval**. Replacement endpoint has zero effects. Sensitivity mutation removing the post-decision context check FAILED with `approval saved a replacement after cancellation`. Restored the check; test PASS. No mutation remains.
- Focused command PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-11 && go test ./internal ./internal/app ./internal/infrastructure/broker ./cmd/thras -run "^(Test.*OrchestrationBoundaries|TestPackageBoundaries|TestWorkspaceLSPRequiresExplicitOptIn|TestStandaloneMCPReviewWithoutTerminal|TestMCP.*|TestLSP.*|TestM5MCPCLIReviewListRevoke)$" -count=1 -timeout=120s'
  ```
  Internal 1.153s, app 1.620s, broker 1.105s, CLI 7.134s. Includes existing API denial/list/revoke, HTTP schema/inventory/grant revocation, stdio credentials/output bounds/cancelled-process reap, CLI interactive exact review, noninteractive refusal/no discovery, repeated reviewed calls without new prompts, LSP current diagnostics/path scope/opt-in/cancellation and Code Mode refusal.
- Full deterministic suite PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-11 && go test ./... -count=1 -timeout=240s -json > /tmp/thras-clean-architecture-11-full.json'
  ```
  CLI 170.467s, app 20.296s; all packages green, **249 top-level tests PASS**. Precise optional skips: `TestCodeModeStopsWhileAwaitingApproval/timed_out` (requires `THRAS_TEST_M2_DEADLINE=1`, real 60-second approval deadline); `TestDelegatedExplorerDeadline` (requires `THRAS_M7_DEADLINE=1`, real 45-second deadline); `TestM4TS01IndependentGate` (requires `THRAS_TS01_TOOLCHAIN`, independent TS-01 toolchain gate). Two are top-level skips, one is a subtest; packages with no test files are not acceptance-test skips. No live inference, private M8 benchmark, real push/PR, TUI or M9 acceptance ran. `evals/m8/gpt-review` ran ordinary deterministic Go tests only. Original acceptance criterion text is preserved; checkboxes reflect only verified API/CLI/import evidence.

- Additional race-enabled real-fixture selection PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-11 && go test ./internal/app ./internal/infrastructure/broker ./cmd/thras -race -run "^(TestMCPAPICancelledReplacementKeepsReviewedConnection|TestStandaloneMCPReviewWithoutTerminal|TestMCPHTTPReviewedInventory|TestMCPStdioBoundsCredentialsAndCancellation|TestLSPAPIExactDirectoryAnnouncementAndCancellation|TestLSPCancellationReapsServerWithoutCleanResult|TestM5MCPCLIReviewListRevoke)$" -count=1 -timeout=120s'
  ```
  App 1.976s, broker 3.005s, CLI 16.882s; no race failures. macOS linker emitted `LC_DYSYMTAB` warnings, not test failures. The real LSP cancellation/reap fixture **ran and passed**, independently of the three unrelated optional gate skips above.

### Remaining integration scope

- Ticket 12 still owns the application-wide import audit (including residual `internal/app` exemptions and concrete public contracts), final executable wiring/obsolete-API cleanup, remaining execution transitions such as delegation/Git as their own tickets land, and SAD/ATS/M9 preparatory evidence. This ticket does not claim all-layer inversion or TUI acceptance. Ticket 05's concurrent review/diff work is not replaced or claimed here.

### Commit and integration synchronization

- Implementation/evidence committed as `6fed4f6e58dbd1de3a5073341b5b7b8417907228`. Then ran `git merge refactor/clean-architecture` in this ticket worktree: **Already up to date** against latest integration `9ef3df2`. `git merge-base --is-ancestor refactor/clean-architecture HEAD` PASS. No main-worktree edits; all inherited worker changes preserved in the commit.
- Repeated the focused selection above after the merge with `-json`, saved to `/tmp/thras-clean-architecture-11-post-merge.json`: **22 top-level tests PASS, zero skips/failures** (internal 0.821s, broker 0.911s, app 1.392s, CLI 9.265s). Full suite and race selection above ran on the same production/test behavior before this no-op merge; only standard-library import grouping and tracker evidence changed afterward. `git diff --check` and staged diff check PASS; worktree clean before this evidence-only follow-up.

