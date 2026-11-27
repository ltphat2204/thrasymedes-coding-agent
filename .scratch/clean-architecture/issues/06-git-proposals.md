# 06: Commit, push và pull request

**What to build:** Chuyển luồng tạo và duyệt Git proposal của commit, push và PR qua use case dùng chung.

**Blocked by:** [05 Diff và pinned review](05-diff-and-pinned-review.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — Git proposal API đã chia sẻ; concrete Git/process execution vẫn nằm trong application.

- [ ] CLI giữ hành vi, output và exit code cho từng lệnh.
- [ ] Approval chỉ áp dụng cho hành động và nội dung đã duyệt. Từ chối hoặc thay đổi nội dung không thực thi proposal cũ.

## Hiện trạng và phần còn lại

- **Đã có:** [commit](../../../internal/app/commit.go), [push](../../../internal/app/push.go) và [PR preparation](../../../internal/app/pull_request.go) được CLI dùng chung. PR observation đã có port `PullRequestGitHub`; giữ port này. PR hiện được tạo thủ công từ thông tin đã pin; legacy `pr create` không cấp quyền remote write.
- **Còn thiếu:** chuyển concrete Git/subprocess/filesystem trong [commit adapter](../../../internal/app/commit_git.go) và [push adapter](../../../internal/app/push_git.go) sang infrastructure; inject qua ports thay vì tự chọn implementation trong app. Tách proposal/gate orchestration khỏi concrete journal, review storage và mutation lock. Giữ fingerprint, exact approval, stale refusal và started-without-result là unknown/no-replay; không khôi phục tự động tạo PR.
- **Kiểm chứng cần rerun:** [commit](../../../cmd/thras/m6_commit_test.go), [offline push CLI](../../../cmd/thras/push_test.go), [manual PR/legacy refusal](../../../cmd/thras/pull_request_test.go), [startup Git boundary](../../../cmd/thras/m6_git_boundary_test.go), [push approval/drift/unknown](../../../internal/app/push_test.go) và [read-only GitHub adapter](../../../internal/infrastructure/github/pull_request_gh_test.go) regressions. Không dùng live push/PR để thay thế deterministic verification.
