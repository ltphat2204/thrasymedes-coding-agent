# 06: Commit, push và pull request

**What to build:** Chuyển luồng tạo và duyệt Git proposal của commit, push và PR qua use case dùng chung.

**Blocked by:** [05 Diff và pinned review](05-diff-and-pinned-review.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** complete for ticket 06 — commit/push/manual PR proposal, revalidation, consent, gates và unknown/no-replay policy nằm trong `usecase/session`; Git/process/filesystem/ref/index transaction adapters được inject qua `sessionruntime`. Delegation execution và final whole-application enforcement còn ticket 12.

- [x] CLI giữ hành vi, output và exit code cho từng lệnh.
- [x] Approval chỉ áp dụng cho hành động và nội dung đã duyệt. Từ chối hoặc thay đổi nội dung không thực thi proposal cũ.

## Hiện trạng ban đầu và phần còn lại

Các ghi chú baseline dưới đây mô tả trước khi triển khai; evidence sau khi chuyển boundary nằm trong Comments.

- **Đã có:** [commit](../../../internal/app/commit.go), [push](../../../internal/app/push.go) và [PR preparation](../../../internal/app/pull_request.go) được CLI dùng chung. PR observation đã có port `PullRequestGitHub`; giữ port này. PR hiện được tạo thủ công từ thông tin đã pin; legacy `pr create` không cấp quyền remote write.
- **Còn thiếu:** chuyển concrete Git/subprocess/filesystem trong [commit adapter](../../../internal/app/commit_git.go) và [push adapter](../../../internal/app/push_git.go) sang infrastructure; inject qua ports thay vì tự chọn implementation trong app. Tách proposal/gate orchestration khỏi concrete journal, review storage và mutation lock. Giữ fingerprint, exact approval, stale refusal và started-without-result là unknown/no-replay; không khôi phục tự động tạo PR.
- **Kiểm chứng cần rerun:** [commit](../../../cmd/thras/m6_commit_test.go), [offline push CLI](../../../cmd/thras/push_test.go), [manual PR/legacy refusal](../../../cmd/thras/pull_request_test.go), [startup Git boundary](../../../cmd/thras/m6_git_boundary_test.go), [push approval/drift/unknown](../../../internal/app/push_test.go) và [read-only GitHub adapter](../../../internal/infrastructure/github/pull_request_gh_test.go) regressions. Không dùng live push/PR để thay thế deterministic verification.

## Comments

### Actual inward Git policy and transaction boundary

- Verified clean `/tmp/thras-clean-architecture-06`, branch `refactor/clean-architecture-06`, base `4da045bf48cc9a99c51289b61cf0c6027fdd3ae9`. Read AGENTS/tracker/spec, ticket 03/05 Comments, ADR 0023/0005, GLOSSARY, TDD/tests/mocking skill and `/tmp/thras-clean-architecture-recon.md`. Queried the shared Graphify graph: zero current commit/push/PR implementation nodes; verified current source directly rather than trusting that stale graph. Also read `/tmp/thras-clean-architecture-final-audit.md` for ticket 12 coordination. No main-worktree edits.
- [Commit](../../../internal/usecase/session/commit.go), [push](../../../internal/usecase/session/push.go) and [manual PR preparation](../../../internal/usecase/session/pull_request.go) now own actual proposal, exact action comparison, consent, stale refusal, receipt eligibility, fast-forward, gate and unknown/no-replay decisions inward. App Git files contain only inward aliases and pure forwarding functions with explicit dependencies. No mutable business-function hooks, hidden app facade construction, auto remote PR creation or implicit concrete defaults were added.
- [Consumer-owned Git ports](../../../internal/usecase/session/git_ports.go) describe repository facts and a coherent reviewed-candidate publication transaction, not a generic repository/framework. `CommitCandidate.WithLock` acquires/verifies/stages the index lock before invoking the synchronous inward policy callback. That callback decides/starts the gate, requests exact object creation/ref preparation, revalidates while the ref locks are held, attempts publication and records the known failure or success. Errors after attempted ref publication wrap `ErrCommitPublicationUnknown`; inward policy never finishes those as known failures. This preserves the original index-lock/start/object/ref-lock/revalidation/publication/receipt order; neither the whole mixed `publishCommit` orchestration nor gate policy moved into an adapter.
- [Commit adapter](../../../internal/infrastructure/sessionruntime/commit_git.go) owns Git command/environment construction, private object directories/indexes, secure live postimage checks, raw object creation, held ref transactions and index publication/cleanup. [Push adapter](../../../internal/infrastructure/sessionruntime/push_git.go) owns the isolated repository snapshot and exact observed-remote transport. Checkout hooks, filters, helpers, caller Git environment, unrelated staged/unstaged/untracked contents and raw reviewed bytes retain their existing boundaries. No new helper hooks were added; the existing generated isolated pre-push comparison hook is unchanged.
- Reused ticket 05's inward reviewed values and `PinReviewEvidence` against the already-held owner journal; review reopen/fingerprint validation uses `ShowWorkspaceReview` and its exact persisted input-byte validation. No live-tree repinning or second owner journal open. Push's same-owner commit receipt path reads its held journal; cross-session lookup uses inward commit status.
- Removed all three ticket 03 `WorkflowDependencies.CommitProposal/CheckTicketCheckout/VerifyTicketCommit` callbacks and executable/test assignments only after workflow called the actual inward methods. The executable selects the concrete sessionruntime bundle; its Git capability is additive inside existing core Dependencies. All eight RunOptions capabilities remain **Session, Providers, Resources, Delegation, Inspection, Workspace, LSP, MCP**. Manual PR preparation still only resolves published refs through the original read-only `PullRequestGitHub.Resolve`; legacy approval cannot authorize a remote write.
- Deleted now-unused `session_legacy.go` helpers `validObjectID`, `canonicalWorkspace`, `checkWorkspace`, `identityNumbers`, `headerMode` and `provider` after checking their callers. Remaining concrete Session attachment/extension exists only for delegation execution, explicitly ticket 12; it was not hidden, renamed or claimed complete here.

### Approved API/CLI/import seams and deterministic evidence

- Import-seam RED: `rtk proxy sh -c 'cd /tmp/thras-clean-architecture-06 && go test ./internal -run "^TestGitOrchestrationBoundaries$" -count=1'` failed on missing inward Git files, concrete/OS imports, nonforwarding facade bodies and all three workflow callback fields. GREEN after extraction. The separate [Git guard](../../../internal/git_architecture_test.go) checks core Git files/ports and facades, prevents named shadow implementations elsewhere in app, rejects restored workflow callbacks and forbids Git adapter gate/outcome orchestration. Existing guards were retained, not replaced.
- Added [terminal-free public API coverage](../../../internal/app/git_api_test.go), `TestGitProposalAPIExactConsentKnownFailureAndUnknownNoReplay`, with real session/broker/Git/filesystem adapters and scripted external model I/O. It verifies wrong-fingerprint refusal, rejection without effects, exact approved path publication, unrelated index/worktree preservation, a real known prepublication object failure, lost durable completion remaining unknown after reopen and refusal to replay. A journal-boundary decorator checks that start occurs under the real index lock; it injects only completion-storage failure, not an alternative Git executor.
- Sensitivity RED → restored GREEN: temporarily invoked `StartGate` before `CommitCandidate.WithLock`; the API test failed `commit start escaped index lock ... index.lock: no such file or directory`. Restored the correct implementation and reran successfully. No sensitivity mutation remains.
- Reused all five existing private-seam push regressions by moving their local HTTP Git fixture into [sessionruntime tests](../../../internal/infrastructure/sessionruntime/push_test.go); calls now exercise public `core.PushProposal` with real adapters, not the removed private `pushProposal`. The fixture is the only place allowed to substitute local HTTP for validated GitHub HTTPS. Added `TestPushOwnerCommitReceiptUsesHeldJournal`; the fixture rejects any owner-journal inspection/reopen. Exact approval, no checkout hook execution, every merge parent, invalid targets/helpers, local/remote drift, non-fast-forward, transport/ref race and unknown after actual disposable-fixture publication all remain covered.
- Focused command PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-06 && go test ./internal ./internal/app ./internal/infrastructure/sessionruntime ./internal/infrastructure/github ./cmd/thras -run "^(Test.*Boundaries|TestChatResumeDoesNotShadowInwardSession|TestGitProposalAPI.*|TestPush.*|TestM6Commit.*|TestM6GitBoundary.*|TestM6OrdinaryCheckApprovalCannotOverrideGitBoundary|TestM6PR.*|Test.*PullRequest.*|TestTicketWorkflowAPI.*|TestM6TicketWorkflow.*|TestM6ReadOnlyGitTicket.*|TestM6TwoTicketIndependentGate|TestReviewAPI.*)$" -json -count=1 -timeout=150s'
  ```
  `/tmp/thras-clean-architecture-06-focused.json`: **36 top-level tests PASS, zero test skips/failures** (CLI 48.448s, app 5.158s, sessionruntime 23.419s). Includes all three M6 commit regressions (including kill-before-completion), offline push status/approval, manual PR/legacy refusal, Git startup boundary and ordinary-check bypass refusal, workflow commit/dependency gates and review evidence. Read-only GH adapter's `TestGHAdapterUsesOnlyPinnedGitHubAPI` is covered by the full suite, not this initial focused name pattern.
- Full default deterministic suite PASS:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-06 && go test ./... -json -count=1 -timeout=240s'
  ```
  `/tmp/thras-clean-architecture-06-full.json`: **254 top-level tests PASS, zero failures** (CLI 172.253s, app 7.470s, sessionruntime 19.333s). Default opt-in skips: `TestDelegatedExplorerDeadline`, `TestM4TS01IndependentGate`, and `TestCodeModeStopsWhileAwaitingApproval/timed_out`. No live provider, real external push/PR, private M8 evaluation, TUI or M9 acceptance ran; all publication was confined to disposable local Git fixtures. `evals/m8/gpt-review` ran ordinary deterministic Go tests only. Criterion wording above is unchanged; checks reflect verified API/CLI/import behavior, not M9 acceptance.

### Ticket 12 handoff

- Remaining delegation execution is still in app/delegate.go, with concrete app Session attachment/extension and Workflow.OpenSession composition callback. Do not remove those by concealing child execution in an adapter. Reuse core Session/Journal/ReviewSource and existing scope/lease/budget semantics when migrating it inward.
- App Git aliases/forwarders now depend only inward; final 12 should remove obsolete facade APIs/aliases or enforce the whole surviving app package, including platform files and transitive contracts. The current general package guard still skips app; this ticket adds focused Git ownership enforcement but does not claim whole-application enforcement. The final audit also identifies remaining manual-compaction lifecycle and broker/Code Mode coordination outside the named use-case layer; those are not ticket 06 completion claims.
- Shared wiring/helper changes for 12: core Dependencies gained Git; sessionruntime.Dependencies explicitly supplies it; CLI Git commands receive the existing Session bundle. Root/test workflow helpers lost only the three Git callbacks. `session_legacy.go` retains only attach/legacyExtensions/redact for delegation; the unused six helper bridges listed above were removed. No delegation execution, app-mode aliases or global import enforcement was broadened here.

### Final committed-candidate synchronization and evidence

- Implementation committed as `6f41d08f3d18dd564f5a8b0f5b5c596ea1b7e9c8`. Ran `git merge refactor/clean-architecture` in this ticket worktree: **Already up to date** against integration `4da045bf48cc9a99c51289b61cf0c6027fdd3ae9`; `git merge-base --is-ancestor refactor/clean-architecture HEAD` PASS. No main-worktree edits. Verification platform: **Go 1.25.5, darwin/arm64, Darwin 25.6.0**.
- Final focused command PASS on that committed candidate:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-06 && go test ./internal ./internal/app ./internal/infrastructure/sessionruntime ./internal/infrastructure/github ./cmd/thras -run "^(Test.*Boundaries|TestChatResumeDoesNotShadowInwardSession|TestGitProposalAPI.*|TestPush.*|TestM6Commit.*|TestM6GitBoundary.*|TestM6OrdinaryCheckApprovalCannotOverrideGitBoundary|TestM6PR.*|TestGHAdapterUsesOnlyPinnedGitHubAPI|TestTicketWorkflowAPI.*|TestM6TicketWorkflow.*|TestM6ReadOnlyGitTicket.*|TestM6TwoTicketIndependentGate|TestReviewAPI.*)$" -json -count=1 -timeout=150s'
  ```
  `/tmp/thras-clean-architecture-06-final-focused.json`: **37 top-level tests PASS, zero skips/failures**, now explicitly including read-only `TestGHAdapterUsesOnlyPinnedGitHubAPI` (CLI 46.033s, app 5.316s, sessionruntime 22.796s, GitHub 2.828s).
- Final full command PASS on the same candidate:
  ```sh
  rtk proxy sh -c 'cd /tmp/thras-clean-architecture-06 && go test ./... -json -count=1 -timeout=240s'
  ```
  `/tmp/thras-clean-architecture-06-final-full.json`: **254 top-level tests PASS, zero failures** (CLI 175.740s, app 7.573s, sessionruntime 20.792s). Same two default opt-in top-level skips and one deadline subtest skip as recorded above. This supersedes the earlier run for final implementation evidence. `git diff --check` and staged check PASS before commit; only this evidence follow-up changes after the final test run. No live/private evaluation, real external push/PR or M9 acceptance is claimed.
