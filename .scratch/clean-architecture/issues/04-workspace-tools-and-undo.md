# 04: Workspace checks, edits, checkpoints và undo

**What to build:** Dùng API chung cho tác vụ workspace và tách policy của Tool Broker khỏi I/O theo nhóm thao tác.

**Blocked by:** [03 Alignment, planning và ticket workflow](03-alignment-and-ticket-workflow.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — workspace API và shared execution policy đã có; application còn mở concrete workspace/journal adapters.

- [ ] Project check, edit, workspace checkpoint và undo giữ hành vi hiện tại với dữ liệu cũ.
- [ ] Ghi yêu cầu trước prompt, ghi quyết định và bắt đầu trước tác động, rồi ghi kết quả. Denial không tạo edit và writer lease vẫn được thực thi.
- [ ] Nested tool call từ Code Mode đi qua Tool Broker. Kiểm thử xác nhận tác động thực tế lên workspace.

## Hiện trạng và phần còn lại

- **Đã có:** [workspace API](../../../internal/app/workspace.go) cho project discovery, status, checkpoints và undo. [Prepared-action policy](../../../internal/usecase/agent/prepared_action.go) đã dùng chung cho [direct calls](../../../internal/infrastructure/broker/invoke.go) và [nested Code Mode](../../../internal/infrastructure/broker/code.go); giữ implementation này.
- **Còn thiếu:** đặt workspace/checkpoint orchestration sau consumer-owned ports, bỏ concrete broker/session construction và infrastructure types khỏi boundary application. Giữ validation/preparation, filesystem, subprocess và mutation-lock I/O trong infrastructure; policy approval/trace ordering ở use case. Wiring adapters ở executable; không tạo đường thực thi tool thứ hai và không mở rộng quyền của Code Mode.
- **Kiểm chứng cần rerun:** `TestWorkspaceAPIInspectsAndRestoresExistingCheckpoint` trong [workspace API tests](../../../internal/app/workspace_test.go); [checkpoint/undo](../../../cmd/thras/workspace_checkpoint_test.go), [check](../../../cmd/thras/check_test.go), [edit](../../../cmd/thras/edit_test.go), [Code Mode](../../../cmd/thras/code_mode_test.go), [writer lease](../../../cmd/thras/delegate_writer_test.go), và [hook refusal](../../../internal/infrastructure/broker/hooks_test.go) regressions. Xác nhận effects trên file thật, denial không ghi, lease serialization và nested-call ordering; các test này chưa được rerun trong baseline reconciliation.
