# 12: Hoàn tất ranh giới lớp và bằng chứng chuẩn bị M9

**What to build:** Chốt chuyển đổi toàn bộ CLI, xác nhận core có thể tái sử dụng và ghi bằng chứng chuẩn bị cho M9.

**Blocked by:** [03 Alignment, planning và ticket workflow](03-alignment-and-ticket-workflow.md), [06 Commit, push và pull request](06-git-proposals.md), [07 Accounts, model catalog và probe](07-accounts-models-and-probe.md), [08 Context, compaction, handoff và trace](08-session-inspection-and-compaction.md), [09 Delegation status](09-delegation-status.md), [10 Resources, preferences và memory](10-resources-preferences-and-memory.md), [11 LSP và MCP](11-lsp-and-mcp.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — preparatory docs và một số regression evidence đã có; application-wide import enforcement và final handoff chưa hoàn tất.

- [ ] Xóa điểm gọi infrastructure trực tiếp từ CLI và đường API cũ đã hết caller. Kiểm tra chiều import của bốn lớp và chạy `go test ./...`.
- [ ] Xác minh caller độc lập với terminal qua cùng API, gồm streaming, approval, denial, hủy và resume không replay. Kiểm tra tác động thực tế và tương thích dữ liệu cũ.
- [ ] Ghi ADR, cập nhật SAD và liên kết bằng chứng trong ATS với milestone M9. Giữ nguyên tiêu chí nghiệm thu TUI của M9.

## Hiện trạng và phần còn lại

- **Đã có:** CLI production code không trực tiếp import infrastructure; [import test](../../../internal/architecture_test.go) kiểm tra bốn layer có tên. [ADR 0023](../../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md), [SAD](../../../docs/spec/0001-go-coding-harness/sad.md#5-go-package-and-module-boundaries), [ATS preparatory evidence](../../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) và [M9 milestone](../../../docs/milestones/0011-full-screen-tui.md) đã liên kết và giữ TUI acceptance riêng.
- **Còn thiếu:** import test bỏ qua `internal/app` và cho presentation import facade đó. Enforce chiều dependency cho toàn bộ session/workflow/application orchestration sau các ticket 01–11; loại bỏ exemption che concrete adapters và infrastructure types ở API boundary. Kiểm tra final wiring tại executable và xóa APIs cũ khi hết caller. Bổ sung kiểm tra regression cho chính guard nếu cần để tránh green do bỏ sót package.
- **Kiểm chứng:** [baseline đã PASS](../spec.md#verified-baseline-at-bb93dbb) import test, terminal-free session/workflow và legacy CLI journal; kết quả chỉ phản ánh code trước khi hoàn tất inversion. Rerun các caller qua API cuối cùng, xác nhận approval-bound effects, denial, cancellation và unknown/no-replay, rồi chạy `go test ./...` trước handoff. Hiện chưa có full-suite result cho lần reconciliation này.
- **Handoff:** cập nhật SAD theo package tree thực tế và các evidence links sau package moves; giữ ADR ở trạng thái partial cho tới khi đủ bằng chứng. Chỉ tick acceptance khi các tiêu chí gộp trong cùng bullet đều đạt. M9 macOS TUI acceptance không thuộc ticket này; offline core tests không thay thế M9-AC-01/02.
