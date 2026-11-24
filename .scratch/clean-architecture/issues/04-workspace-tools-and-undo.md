# 04: Workspace checks, edits, checkpoints và undo

**What to build:** Dùng API chung cho tác vụ workspace và tách policy của Tool Broker khỏi I/O theo nhóm thao tác.

**Blocked by:** [03 Alignment, planning và ticket workflow](03-alignment-and-ticket-workflow.md)

**Status:** ready-for-agent

[Spec](../spec.md)

- [ ] Project check, edit, workspace checkpoint và undo giữ hành vi hiện tại với dữ liệu cũ.
- [ ] Ghi yêu cầu trước prompt, ghi quyết định và bắt đầu trước tác động, rồi ghi kết quả. Denial không tạo edit và writer lease vẫn được thực thi.
- [ ] Nested tool call từ Code Mode đi qua Tool Broker. Kiểm thử xác nhận tác động thực tế lên workspace.
