# 03: Alignment, planning và ticket workflow

**What to build:** Đưa các quyết định tiến độ và tiếp tục workflow vào use case dùng chung.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — workflow API và gate behavior đã có; orchestration vẫn ở `internal/app` cùng concrete journal/broker.

- [ ] Alignment và planning giữ hành vi CLI hiện tại.
- [ ] Ticket chỉ sẵn sàng khi dependency đã qua gate.
- [ ] Mở lại workflow đang dở giữ quyết định đã ghi, và human gate chưa giải quyết tiếp tục chặn tiến độ.

## Hiện trạng và phần còn lại

- **Đã có:** [alignment](../../../internal/app/alignment.go), [planning](../../../internal/app/planning.go), [resume routing](../../../internal/app/workflow.go) và [ticket runner](../../../internal/app/ticket_workflow.go) đã dùng chung; [domain workflow selector](../../../internal/domain/workflow) là pure policy. CLI không cần một runner riêng.
- **Còn thiếu:** đưa workflow transitions, readiness và recovery orchestration vào use case, qua ports cho journal, pinned artifacts, gates và session dispatch. `StartTicketWorkflow`/`ResumeTicketWorkflow` vẫn mở concrete journal/broker; `runTicketWorkflow` nhận `*session.Log`, `*broker.Workspace`. Giữ validation manifest, dependency order, stale evidence checks, QA/correction gates và unknown-attempt refusal; đưa concrete I/O/wiring ra khỏi orchestration.
- **Kiểm chứng:** baseline đã PASS hai `TestTicketWorkflowAPI*` và `TestResumeRouteReusesApprovedPlanWorkflow` trong [workflow API tests](../../../internal/app/ticket_workflow_test.go). Sau khi chuyển, rerun cùng [alignment](../../../cmd/thras/m6_alignment_test.go), [planning](../../../cmd/thras/planning_test.go), [ticket workflow](../../../cmd/thras/ticket_workflow_test.go) và [two-ticket gate](../../../cmd/thras/m6_gate_test.go) process regressions. Kiểm tra human gate chưa giải quyết vẫn chặn dispatch, không chỉ trạng thái được trả về.
