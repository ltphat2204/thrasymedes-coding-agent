# 02: Chat và resume qua cùng API session

**What to build:** Dùng chung API session và turn cho `chat` và `resume`, với vòng lặp nhập và render ở presentation.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — chat/resume đã dùng chung API; persistence và route contracts còn gắn với infrastructure.

- [ ] Chat giữ luồng nhập và output hiện có.
- [ ] Resume đọc journal cũ và giữ model route đã pin.
- [ ] Recovery báo unknown tool outcome và không chạy lại thao tác đã áp dụng.

## Hiện trạng và phần còn lại

- **Đã có:** [CLI chat](../../../internal/presentation/cli/chat.go) giữ vòng lặp nhập/render; [session](../../../internal/app/session.go) và [resume routing](../../../internal/app/workflow.go) đã chia sẻ orchestration. Có fixture journal v1 từ build trước refactor.
- **Còn thiếu:** chuyển phần mở lại journal, xác minh workspace/pinned route và đọc recovery state sang use case qua ports từ 01; không để public contracts phụ thuộc `session.Header` của infrastructure. Giữ nguyên các quy tắc từ chối route drift, truncated journal, unknown outcome và không replay. Tiếp tục dùng mapping event/CLI riêng thay vì parse journal để render live progress.
- **Kiểm chứng:** baseline đã PASS `TestCLIReadsAndResumesLegacyJournal` trong [legacy tests](../../../cmd/thras/legacy_journal_test.go), terminal-free resume/no-replay trong [session API tests](../../../internal/app/session_api_test.go), và `TestResumeRouteReusesApprovedPlanWorkflow` trong [workflow API tests](../../../internal/app/ticket_workflow_test.go). Rerun sau khi chuyển cùng [chat/resume process regressions](../../../cmd/thras/chat_test.go), gồm `TestResumeReportsInterruptedStartAndWaitsForFreshInstruction` và `TestResumeRejectsWorkspaceRouteAndProjectCheckDrift`. Journal cũ được giữ nguyên prefix, được phép append record mới; không đòi toàn bộ file bất biến sau resume.
