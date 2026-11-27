# 03: Alignment, planning và ticket workflow

**What to build:** Đưa các quyết định tiến độ và tiếp tục workflow vào use case dùng chung.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 03 — alignment, planning, routing, readiness, QA/correction, gate order và recovery orchestration nằm trong `usecase/session`; filesystem/journal adapters được inject. Review/commit còn ports chuyển tiếp được wire rõ tại executable cho tickets 05/06; handoff dùng inward evidence capability của ticket 08 trên journal lock đang giữ.

- [x] Alignment và planning giữ hành vi CLI hiện tại.
- [x] Ticket chỉ sẵn sàng khi dependency đã qua gate.
- [x] Mở lại workflow đang dở giữ quyết định đã ghi, và human gate chưa giải quyết tiếp tục chặn tiến độ.

## Hiện trạng ban đầu và phần còn lại

Các ghi chú baseline dưới đây mô tả trước khi triển khai; evidence sau khi chuyển boundary nằm trong Comments.

- **Đã có:** [alignment](../../../internal/app/alignment.go), [planning](../../../internal/app/planning.go), [resume routing](../../../internal/app/workflow.go) và [ticket runner](../../../internal/app/ticket_workflow.go) đã dùng chung; [domain workflow selector](../../../internal/domain/workflow) là pure policy. CLI không cần một runner riêng.
- **Còn thiếu:** đưa workflow transitions, readiness và recovery orchestration vào use case, qua ports cho journal, pinned artifacts, gates và session dispatch. `StartTicketWorkflow`/`ResumeTicketWorkflow` vẫn mở concrete journal/broker; `runTicketWorkflow` nhận `*session.Log`, `*broker.Workspace`. Giữ validation manifest, dependency order, stale evidence checks, QA/correction gates và unknown-attempt refusal; đưa concrete I/O/wiring ra khỏi orchestration.
- **Kiểm chứng:** baseline đã PASS hai `TestTicketWorkflowAPI*` và `TestResumeRouteReusesApprovedPlanWorkflow` trong [workflow API tests](../../../internal/app/ticket_workflow_test.go). Sau khi chuyển, rerun cùng [alignment](../../../cmd/thras/m6_alignment_test.go), [planning](../../../cmd/thras/planning_test.go), [ticket workflow](../../../cmd/thras/ticket_workflow_test.go) và [two-ticket gate](../../../cmd/thras/m6_gate_test.go) process regressions. Kiểm tra human gate chưa giải quyết vẫn chặn dispatch, không chỉ trạng thái được trả về.

## Comments

### Ticket 03 inward workflow implementation and deterministic evidence

- Started with clean `/tmp/thras-clean-architecture-03`, branch `refactor/clean-architecture-03`, HEAD `c7fa2bf`. Read repository/tracker/triage instructions, spec, tickets 01/02 Comments, ADR 0023, glossary, TDD/tests/mocking skill, and `/tmp/thras-clean-architecture-recon.md`. Queried the shared worktree's Graphify graph first: it contains none of the four workflow source files; verified the current implementations directly. No main-worktree edits.
- [Alignment](../../../internal/usecase/session/alignment.go), [planning](../../../internal/usecase/session/planning.go), [routing](../../../internal/usecase/session/workflow.go), and the [ticket runner](../../../internal/usecase/session/ticket_workflow.go) now own the actual policy inward. The app files contain only aliases and forwarding functions, with no mutable business-function hooks. Readiness/dependency ordering, pending/rejected/unknown gate stops, explicit correction, independent review evidence validation, live artifact checks, handoff acceptance, commit boundaries and incomplete-attempt refusal remain in the use case, not an infrastructure `RunWorkflow` or facade callback.
- Reused ticket 01's single core Session, Journal, domain Header and WorkspaceIdentity. Journal gate operations and `LastRecord` return inward receipts. [WorkflowDependencies](../../../internal/usecase/session/workflow_ports.go) is the cohesive consumer-owned I/O seam; PlanningReader/PlanningWorkspace keep read-only planning and artifact freshness separate from concrete broker/filesystem types. Pure review evidence and workflow history moved to domain/session, with infrastructure aliases retaining identical persisted fields/tags. No migration or new executor.
- [Runtime workflow adapters](../../../internal/infrastructure/sessionruntime/workflow.go) own exact-directory resolution, symlink-preserving manifest path joining, bounded reads, persisted envelope mapping and live edit comparisons. Semantic manifest validation stays inward. Plan consumption still performs **gate start → create workflow → persist state → finish receipt → dispatch**. Existing PlanDraft.Revalidate checks repository revision and exact pinned artifact digests before consuming approved plans and before initial dispatch.
- [Executable composition](../../../cmd/thras/main.go) selects concrete session adapters plus explicit transitional `Review`, `ShowReview`, `CommitProposal`, `CheckTicketCheckout`, `VerifyTicketCommit`, and session-open callbacks. Those review/Git policies remain owned by tickets 05/06, not silently claimed here. The session-open callback only attaches remaining capability extensions, never workflow policy. Removed **only DraftPlan** from Extensions and its facade bridge; guidance/compaction/delegation transitions remain owned by their tickets. A narrow handoff transition is temporary until ticket 08's inward capability merges.
- Import-seam TDD: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-03 && go test ./internal -run "^TestWorkflowOrchestrationBoundaries$" -count=1'` first FAILED on workflow concrete/OS imports, facade receiver methods and missing inward files; after extraction PASSED. The package import check covers all core workflow production files, and the existing all-app shadowing guard now covers Alignment/ResumeAlignment/RevisePlan/ResumeRoute/ResumePlannedTickets too.
- Strengthened terminal-free `TestTicketWorkflowAPIWaitsForQAAndResumesInDependencyOrder`: two ordinary reopens (not merely cancelled invocations) retain the same pending QA ID/fingerprint and make no additional model requests; the dependent listed first still cannot dispatch. Sensitivity mutation omitting the pending-QA return FAILED on unexpected provider dispatch 3; restoring the stop PASSED. No mutation remains. Existing API tests retain incomplete-attempt no-replay and finished-plan workflow receipt reuse.
- All ticket regressions PASS (no skips): `TestM6AlignmentWaitsUntilAnExplicitMatchingDecision`, `TestM6RejectAlignmentDoesNotContinue`, all three `TestAdaptive*` planning tests (including stale-plan refusal and clarification), all four standalone workflow tests (including rejection/correction, cycles and invalid Git), `TestM6ReadOnlyGitTicketDoesNotRequireCommit`, and `TestM6TwoTicketIndependentGate`. The independent verifier reported two gated ticket commits, denied reviewer write, ordinary per-edit approvals, and preservation of unrelated staged/unstaged/untracked work. These are disposable local Git fixtures, not real pushes/PRs.
- Focused command PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-03 && go test ./internal ./internal/app ./cmd/thras -run "^(TestWorkflowOrchestrationBoundaries|TestPackageBoundaries|TestChatResumeDoesNotShadowInwardSession|TestProviderOrchestrationBoundaries|TestTicketWorkflowAPI.*|TestResumeRouteReusesApprovedPlanWorkflow|TestM6Alignment.*|TestM6RejectAlignment.*|TestAdaptive.*|TestM6TicketWorkflow.*|TestM6ReadOnlyGitTicket.*|TestM6TwoTicketIndependentGate|TestM6PRPreparationAndLegacyApprovalNeverWriteRemotely)$" -count=1 -timeout=120s'
  ```
- Full deterministic regression PASS after ticket 07 merge: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-03 && go test ./... -count=1 -timeout=240s'` (CLI 164.460s, app 22.029s, every package green). The initial full run exposed a direct CLI PR/gate fixture without session dependencies; fixed that caller with explicit `RunOptions{Session: applicationDependencies()}` rather than restoring a concrete default. The manual-PR regression then PASS. No live provider, private M8 run, real push/PR, or M9 acceptance was performed; `evals/m8/gpt-review` ran only ordinary deterministic Go tests.
- Integration synchronization: merged ticket 07 (`f268a1d`) preserving `RunOptions{Session,Providers}` and both architecture guards; subsequently merged latest integration ticket 09 (`e7c9b6e`) preserving additive Delegation wiring and status guard. Final post-merge verification is recorded in the follow-up below.

### Next ticket 04 boundary

- Reuse the existing core Session/Journal/WorkspaceIdentity, PlanningReader/PlanningWorkspace artifact ports and inward review DTOs; do not move filesystem metadata or private checkpoint bytes into public contracts.
- Workspace/checkpoint/undo policy is still in app/broker, outside this ticket. Extract actual undo eligibility and unknown-outcome refusal into use cases, not a whole-Undo adapter callback. Keep standalone exact-directory semantics distinct from guidance's enclosing-workspace discovery, and preserve common prepared-action approval/trace ordering.
- Tickets 05/06 should replace the explicit review/commit transitions in WorkflowDependencies and executable wiring, retaining QA freshness and lock/start/unknown semantics. Ticket 08's held-journal evidence capability is now used directly for handoff (see final integration evidence below). Ticket 10 alone removed LoadGuidance; ticket 08 alone removed Compact.

### Final integration and handoff capability reconciliation

- Checkpoint commit `a3bc368` preserved the verified implementation before integration. Merged latest main `ee3e531a2fe492961fb0b2b4477fdb6240f9a758` (07/09/10/08) in this ticket worktree. Preserved all five CLI RunOptions capabilities: **Session, Providers, Resources, Delegation, Inspection**, including narrow Guidance/Memory/CheckTimeout injection and the inspection exact-workspace port. Retained each ticket's architecture guards and additive API tests. No main-worktree changes.
- Removed the temporary `WorkflowDependencies.SaveHandoff`, its concrete Log.SaveHandoff shim and duplicate text-limit constant. After QA gate start, acceptance now obtains the inward EvidenceView through the **already-held source journal** and invokes its SaveHandoff policy directly. No partial Session is constructed; no model/provider or second journal opens. This preserves the original gate-start/handoff/finish order and unknown-on-interruption behavior while reusing ticket 08's eligibility policy.
- Terminal-free workflow composition now layers its explicit review/commit/session-open callbacks onto ticket 10's `sessionDependencies()` helper, retaining injected guidance/memory rather than introducing a default. The compatibility workflow API uses forwarding functions rather than mutable global function variables.
- Final focused command PASS (no skips):
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-03 && go test ./internal ./internal/app ./cmd/thras -run "^(Test.*OrchestrationBoundaries|TestPackageBoundaries|TestChatResumeDoesNotShadowInwardSession|TestTicketWorkflowAPI.*|TestResumeRouteReusesApprovedPlanWorkflow|TestM6Alignment.*|TestM6RejectAlignment.*|TestAdaptive.*|TestM6TicketWorkflow.*|TestM6ReadOnlyGitTicket.*|TestM6TwoTicketIndependentGate|TestM6PRPreparationAndLegacyApprovalNeverWriteRemotely)$" -count=1 -timeout=120s'
  ```
  Results: internal 0.734s, app 1.098s, CLI 10.125s. All ticket 03 regressions and additive orchestration/import guards PASS after integration and handoff reconciliation.
- Final full deterministic suite PASS after that reconciliation: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-03 && go test ./... -count=1 -timeout=240s'` (CLI 160.282s, app 19.158s, every package green). `git diff --check` and staged diff check PASS. No live/private M8/real push/PR/M9 acceptance was run. Ticket criteria wording was preserved; checkboxes reflect these API/CLI/import results, not TUI acceptance.
