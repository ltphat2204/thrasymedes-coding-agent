# M9-05 — Shared explicit session auto-write

Status: offline implementation verified; no M9 internal/live acceptance claimed.

Sources: [ticket 05](issues/05-share-session-auto-write.md), [working spec](spec.md), [ADR 0024](../../docs/adr/0024-scope-session-auto-write-to-direct-edits.md), [M9-AC-02](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).

## Scope and authority

- Fresh `thras run`, `thras chat`, and `thras tui` accept explicit `--auto-write`. Shared session configuration installs an invocation-only Tool Broker grant; no header, saved preference or resume permission is added. `AutoWrite` with resume/pinned review/workflow-owned construction is refused before journal mutation. Child construction does not copy the grant, and delegated scope independently excludes eligibility.
- Eligibility requires a concretely validated prepared edit, the direct main-agent dispatch and unchanged scope/workflow checks. It is not a presentation callback that returns human approval. Nested Code Mode dispatch never consumes the grant.
- An eligible action records `edit.authorized` with the exact call and `mode: session-auto-write`, then retains the existing mutation lease, freshness checks, durable `tool.started`, private edit intent, atomic publication and durable `tool.completed`. No `approval.requested`/`approval.decided` is fabricated. Checkpoint attribution still derives from recorded start/intent/result, never displayed success or current file bytes.
- Successful results carry the bounded exact pre/postimages and authorization kind. CLI text/JSON diagnostics and TUI transcript show the completed quoted change; JSONL exposes the typed tool result. The TUI compact status identifies the mode. A refused/unknown edit does not carry a completed diff. Default edits retain their existing human decision and result text.
- Commands, unavailable shell access, Git boundaries/proposals, nested/child edits and checkpoint restoration retain their existing policy. No commit/push execution changes were made.

## Approved seams and independent oracles

User-approved seams: production CLI/TUI entrypoints through deterministic PTYs and the shared real Tool Broker. Scripted HTTP responses use the existing test transport; filesystem, journal, lease, checkpoint and Git operations are real disposable fixtures. Screen checks are paired with independent effects/receipts, not used as proof of publication.

| Behavior | Evidence |
| --- | --- |
| CLI opt-in skips prompts without claiming human approval | `TestAutoWriteCLIRecordsSessionAuthorizationAndCompletedDiff`: exact workspace bytes, correlated authorization/start/result, completed pre/postimage, completed checkpoint. |
| TUI mode and completed diff | `TestAutoWriteTUIShowsModeAndCompletedDiffWithoutPrompt`: real controlling PTY/key input, no pending approval, quoted pre/postimage, active mode, restored terminal, same journal/checkpoint assertions. |
| Default and resumed sessions | Existing default edit/review/denial PTYs remain green. `TestAutoWriteNeverSurvivesCLIOrTUIResume` covers CLI→CLI, CLI→TUI, TUI→CLI and TUI→TUI: idle reopen does not append or infer; sentinel user bytes survive; a fresh edit requires exact review and denial; only the original edit has a start/authorization. `TestAutoWriteResumeOptInIsRefusedWithoutAppending` checks both entrypoints. |
| Denied and prohibited commands / Git | `TestAutoWriteKeepsProjectCheckApprovalInBothPresentations` proves the edit completed but denied check has no start/marker. `TestAutoWriteCannotEnableCommandsOrPublishGitInEitherPresentation` proves prohibited checks, shell, commit and push do not execute, while independently comparing HEAD and raw index bytes and preserving unrelated staged work. |
| Nested and child edits | `TestAutoWriteKeepsNestedCodeModeApprovalInBothPresentations` exercises real verified macOS Code Mode from both PTYs: denial, no nested start/checkpoint/authorization. `TestDelegatedWriterScopeApprovalAndAttribution` now covers default and opted-in parents with approved/denied/unavailable child decisions; scope, sensitivity, ownership and checkpoint checks remain. `TestAutoWriteBrokerDoesNotAuthorizeDelegatedWriter` also excludes a child even when its own broker flag is set. |
| Validation, stale input, writer leases | Real-broker tests reject traversal/Git metadata/symlinks/oversized text/credentials/sensitive workflow edits. Mutation at the authorization observation changes contents, identity or permissions before execution; another directory-inode writer lease blocks publication. Refusals produce no start/checkpoint/completed diff. |
| Durable failure / recovery | `TestAutoWriteBrokerRequiresDurableStartAndRetainsUnknownResult`: failed start leaves original bytes; failed result after publication leaves an unknown checkpoint, and reopening the real journal preserves an unknown edit outcome without replay. Existing checkpoint restore/staleness and session recovery suites also pass. |

## Red → green and regressions

1. CLI tracer first failed with exit 2 because `--auto-write` did not exist ([red log](evidence/05-red-cli.log)); adding the shared configuration, broker policy, distinct receipt/recovery handling and completed-edit result made the tracer pass.
2. TUI tracer then failed at production startup with unsupported-flag usage ([red log](evidence/05-red-tui.log)); additive flag/status/completed-result rendering made it pass.
3. Added protected-class and independent-effects regressions at those same seams. Initial full regression exposed an unnecessary default CLI diagnostic ahead of the session ID and an oversized default TUI startup explanation affecting a fixed scroll scenario. Removed both default startup additions: diagnostics/explanation are opt-in-only, while compact TUI mode remains visible. The failing trio plus all feature tests passed, then the full suite passed. PTY diagnostic drain readers are explicitly closed/joined in cleanup.

## Verification

Environment: Go `go1.25.5`, Darwin/arm64. Commands run only from `/tmp/thras-m9-05`, branch `m9/05-auto-write`.

- `go test ./...` — **PASS**, production-entrypoint package 181.239s; [full output](evidence/05-suite.log).
- `go test -race ./cmd/thras -run '^TestAutoWrite|^TestDelegatedWriterScopeApprovalAndAttribution|TestRunAppliesOnlyTheReviewedEditAndContinues|TestTUI.*Review' -count=1` — **PASS**, 112.711s; [output](evidence/05-pty-race.log).
- After joining the no-prompt PTY diagnostic readers, `go test -race ./cmd/thras -run '^TestAutoWrite|^TestDelegatedWriterScopeApprovalAndAttribution' -count=1` — **PASS**, 105.066s; [output](evidence/05-final-feature-race.log).
- `go test -race ./internal/infrastructure/broker ./internal/app ./internal/infrastructure/session ./internal/usecase/agent` — **PASS**; [output](evidence/05-core-race.log).
- `go vet ./...` — **blocked by eight existing unkeyed alias-literal diagnostics** in unchanged `internal/infrastructure/codeintel/results.go`, `internal/infrastructure/session/workspace.go`, and `internal/infrastructure/session/worktree.go`; [output](evidence/05-vet.log). `go vet -composites=false ./...` passes. No unrelated source edits made to suppress these diagnostics.
- `git diff --check` — **PASS**.

Race linking reports the existing macOS `LC_DYSYMTAB` warning; test/race commands exit successfully, with no race report.

## Limits and handoff

These are test-executable production-dispatch PTYs with deterministic provider injection, **not a separately pinned release binary**, real-account exercise, live inference, external pilot or M9-AC-01/02 signoff. No live inference, real account access/actions, private evaluation cases, or original-worktree modifications were performed. ATS/milestone acceptance criteria are unchanged.

Ticket 06 owns slash commands/session switching and independently touches TUI `model.go`/`run.go`. The additive changes here are `Config.AutoWrite`, `Session.EditMode()`, startup flag/mode, `Screen.SetMode`, and typed completed-edit rendering. On saved-session selection, use a clean resume config without `AutoWrite` and reset `screen.SetMode(candidate.EditMode())`; never reuse the original fresh invocation's grant. Integration merger will verify the combined mode-reset regression when ticket 06 lands.

### Integration follow-up

Tickets 05/06 are now merged separately with `--no-ff`; the deferred patch is applied. [Combined integration evidence](05-06-integration-evidence.md) verifies selected-session mode/grant reset, return to the original opted-in session, and explicit reopen with real edit denial and durable/filesystem/checkpoint oracles. Focused combined tests, core race, ten tracer race repetitions and boundaries pass. The historical standalone verification/limits above remain unchanged; no live M9 acceptance is claimed.
