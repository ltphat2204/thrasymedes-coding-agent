# 05: Diff và pinned review

**What to build:** Đưa diff và bằng chứng pinned review qua các use case dùng chung.

**Blocked by:** [04 Workspace checks, edits, checkpoints và undo](04-workspace-tools-and-undo.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — diff/review dùng chung đã có; pinning và report contracts còn phụ thuộc infrastructure.

- [ ] CLI giữ cách báo cáo diff và bằng chứng review.
- [ ] Diff dành cho review giữ đúng phạm vi agent-only change và phạm vi đã pin.

## Hiện trạng và phần còn lại

- **Đã có:** `WriteWorkspaceDiff` trong [workspace API](../../../internal/app/workspace.go), `Review`/`ShowReview` trong [review API](../../../internal/app/review.go). Diff dùng checkpoint agent-only; review pin input và chạy read-only reviewer.
- **Còn thiếu:** tách review orchestration khỏi concrete journal, pinning/report storage và broker artifact access bằng consumer-owned ports. Thay infrastructure aliases/fields như `ReviewReport`, `ReviewRequest.WorkflowSource` và concrete arguments của `pinReview` bằng inward-facing contracts. Giữ attribution và fingerprint/pinned scope; không thay bằng diff toàn bộ working tree hoặc index.
- **Kiểm chứng cần rerun:** [checkpoint diff](../../../cmd/thras/workspace_checkpoint_test.go), `TestM6FreshPinnedReviewReceivesEvidenceAndCannotWrite` trong [pinned review tests](../../../cmd/thras/m6_pinned_review_test.go), và `TestDelegatedReviewerUsesOnlyPinnedWriterEvidence` trong [writer tests](../../../cmd/thras/delegate_writer_test.go). Đây là regression targets, chưa có signoff cho boundary mới.
