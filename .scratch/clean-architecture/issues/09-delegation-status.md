# 09: Delegation status

**What to build:** Cung cấp truy vấn trạng thái child session qua use case.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — truy vấn status đã dùng chung; read-side contracts còn gắn với concrete session storage.

- [ ] CLI giữ định dạng và exit code của delegation status.
- [ ] Child bị gián đoạn được báo cáo theo dữ liệu ghi nhận, không suy diễn kết quả hoặc chạy lại công việc.

## Hiện trạng và phần còn lại

- **Đã có:** `DelegationStatus`/`WorkspaceDelegationStatus` trong [delegation API](../../../internal/app/delegate.go) đọc recorded outcomes, không resume child; [CLI](../../../internal/presentation/cli/cli.go) giữ rendering và exit-code mapping.
- **Còn thiếu:** đưa read-only inspection qua consumer-owned port thay concrete `session.InspectDelegation` và workspace identity I/O. Thay alias `DelegationReport` của infrastructure bằng inward-facing result; giữ unknown/interruption semantics. Không mở rộng delegation execution hoặc tự chạy lại child.
- **Kiểm chứng cần rerun:** [delegation CLI](../../../cmd/thras/delegate_test.go), [parallel explorer stop/no-replay](../../../cmd/thras/delegate_parallel_test.go), và `TestDelegatedWriterCrashPreservesUnknownEdit` trong [M7 gate](../../../cmd/thras/m7_gate_test.go). Xác nhận status phản ánh journal và không dispatch provider; chưa có rerun/signoff cho nhóm này.
