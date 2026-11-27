# 08: Context, compaction, handoff và trace

**What to build:** Cho CLI và caller khác đọc chứng cứ session và thực hiện compaction hoặc handoff qua API chung.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — inspection/compaction/handoff API đã có; storage, route và public types còn concrete coupling.

- [ ] Giữ output context, trace và khả năng đọc dữ liệu đã lưu.
- [ ] Compaction giữ quy tắc compaction boundary và checkpoint. Handoff giữ nội dung và không chuyển approval.

## Hiện trạng và phần còn lại

- **Đã có:** [context](../../../internal/app/context_budget.go), [compaction](../../../internal/app/compaction.go), [handoff](../../../internal/app/handoff.go) và [trace](../../../internal/app/trace.go) API được CLI dùng chung. Local inspection/handoff không cần inference; manual compaction mở pinned session mà không khởi chạy turn mới.
- **Còn thiếu:** dùng session/model/workspace ports thay concrete storage, broker construction và filesystem identity trong orchestration. Thay public infrastructure aliases `Handoff`, `CodeTrace`, `CompactionResult` và `session.Header` input bằng contracts hướng vào trong; giữ persisted representation và mapping tại adapter. Bảo toàn compaction boundaries, checkpoint recovery và không chuyển approval qua handoff.
- **Kiểm chứng cần rerun:** [context route/budget](../../../cmd/thras/context_test.go), [manual compaction](../../../cmd/thras/compact_test.go), [handoff local/pinned/unknown](../../../cmd/thras/handoff_test.go), [retained trace](../../../cmd/thras/evidence_trace_test.go), và [M3 interruption gate](../../../cmd/thras/m3_gate_test.go). [Legacy journal test](../../../cmd/thras/legacy_journal_test.go) đã PASS ở baseline, cần rerun sau khi chuyển; các regression khác ở đây chưa được rerun trong audit.
