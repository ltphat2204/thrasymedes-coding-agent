# 11: LSP và MCP

**What to build:** Chuyển thao tác LSP và MCP sang use case dùng chung.

**Blocked by:** [04 Workspace checks, edits, checkpoints và undo](04-workspace-tools-and-undo.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — LSP/MCP đã có shared entry points và broker path; contracts, config/grants và concrete adapter construction chưa inverted.

- [ ] LSP và MCP giữ các kiểm tra trust cùng định dạng báo cáo CLI.
- [ ] Tool calls vẫn đi qua Tool Broker. Kiểm thử kiểm tra quy tắc approval hiện hành với adapter tương ứng.

## Hiện trạng và phần còn lại

- **Đã có:** [LSP API](../../../internal/app/lsp.go), [MCP list/load/revoke](../../../internal/app/mcp.go); agent calls đi qua broker và shared prepared-action policy. Giữ invocation-local LSP opt-in và reviewed MCP inventory.
- **Còn thiếu:** thay `codeintel` aliases trong public LSP contracts, inject workspace/code-intelligence adapter qua consumer-owned port. Tách MCP orchestration khỏi concrete broker/config/grant storage và transport construction; nối các adapters tại executable. Giữ validation, trust, per-call approval và cancellation; phân biệt standalone LSP inspection với agent tool dispatch, không thêm approval mới hoặc cho LSP chạy trong Code Mode.
- **Kiểm chứng cần rerun:** [LSP API opt-in](../../../internal/app/workspace_test.go), [standalone MCP API](../../../internal/app/mcp_test.go), [LSP scope/diagnostics/cancellation](../../../cmd/thras/lsp_test.go), [Code Mode refusal](../../../cmd/thras/lsp_codemode_test.go), [MCP review/list/revoke CLI](../../../cmd/thras/mcp_test.go), [HTTP inventory](../../../internal/infrastructure/broker/mcp_test.go) và [stdio bounds/cancellation](../../../internal/infrastructure/broker/mcp_stdio_test.go). Chưa có rerun/signoff cho nhóm này trong baseline reconciliation.
