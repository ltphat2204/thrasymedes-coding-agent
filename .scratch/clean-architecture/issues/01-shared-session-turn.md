# 01: Mở session và chạy turn qua core dùng chung

**What to build:** Chạy `thras run` qua ranh giới domain, use case, infrastructure và CLI presentation. Cho phép caller độc lập với terminal chạy cùng luồng.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — API dùng chung đã có; session lifecycle và wiring còn phụ thuộc concrete adapters.

- [ ] CLI giữ flags, mặc định, exit code và output text/JSON/JSONL.
- [ ] Caller độc lập nhận stream qua sự kiện có kiểu, trả lời approval và hủy turn qua context.
- [ ] Luồng đi qua provider, Tool Broker và journal. Điểm vào `codemode-worker` vẫn hoạt động.

## Hiện trạng và phần còn lại

- **Đã có:** [Session API](../../../internal/app/session.go), [typed events](../../../internal/app/turn_event.go), agent loop và prepared-action policy dùng chung. Executable giữ signals, exit và `codemode-worker` trong [main](../../../cmd/thras/main.go).
- **Còn thiếu:** `Session` giữ `*session.Log`, `*broker.Workspace`; `Open` tự mở journal/broker và [route](../../../internal/app/route.go) tự tạo provider. Chuyển lifecycle orchestration vào use case, định nghĩa outbound ports tại consumer, đưa adapter construction vào executable. Tách các kiểu public khỏi infrastructure và giữ mapping event/journal/CLI ở đúng boundary. Bao phủ orchestration này bằng import check ngay khi chuyển, không chỉ đổi tên package.
- **Kiểm chứng:** baseline đã PASS `TestSessionAPIWithoutTerminal` và `TestSessionOpenCancelsWhileWaitingForWorktreeLease` trong [session API tests](../../../internal/app/session_api_test.go), theo [lệnh baseline](../spec.md#verified-baseline-at-bb93dbb). Rerun sau khi chuyển, cùng [CLI run tests](../../../cmd/thras/run_test.go), [approval/edit tests](../../../cmd/thras/edit_test.go), [check cancellation](../../../cmd/thras/check_test.go), [Code Mode gate](../../../cmd/thras/code_mode_gate_test.go) và [import check](../../../internal/architecture_test.go). Giữ fixture kiểm tra executable worker thật khi đổi wiring.
- **Giới hạn bằng chứng:** cancellation terminal-free hiện kiểm tra model transport và session-open lease, chưa chứng minh dừng check subprocess đang chạy qua caller không terminal. Không tick các tiêu chí chỉ vì baseline xanh trước khi đổi boundary.
