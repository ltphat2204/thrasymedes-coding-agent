# 12: Hoàn tất ranh giới lớp và bằng chứng chuẩn bị M9

**What to build:** Chốt chuyển đổi toàn bộ CLI, xác nhận core có thể tái sử dụng và ghi bằng chứng chuẩn bị cho M9.

**Blocked by:** [03 Alignment, planning và ticket workflow](03-alignment-and-ticket-workflow.md), [06 Commit, push và pull request](06-git-proposals.md), [07 Accounts, model catalog và probe](07-accounts-models-and-probe.md), [08 Context, compaction, handoff và trace](08-session-inspection-and-compaction.md), [09 Delegation status](09-delegation-status.md), [10 Resources, preferences và memory](10-resources-preferences-and-memory.md), [11 LSP và MCP](11-lsp-and-mcp.md)

**Status:** ready-for-agent

[Spec](../spec.md)

- [ ] Xóa điểm gọi infrastructure trực tiếp từ CLI và đường API cũ đã hết caller. Kiểm tra chiều import của bốn lớp và chạy `go test ./...`.
- [ ] Xác minh caller độc lập với terminal qua cùng API, gồm streaming, approval, denial, hủy và resume không replay. Kiểm tra tác động thực tế và tương thích dữ liệu cũ.
- [ ] Ghi ADR, cập nhật SAD và liên kết bằng chứng trong ATS với milestone M9. Giữ nguyên tiêu chí nghiệm thu TUI của M9.
