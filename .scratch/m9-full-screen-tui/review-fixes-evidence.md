# M9 integration review fixes — offline disposition

Status: implemented and deterministically verified; independent review and live M9 acceptance remain separate.

Scope: **only** integration review findings SPEC P2 and STANDARDS P3, based on `1886965` (`integration/m9-full-screen-tui`), implemented in `/tmp/thras-m9-review-fixes`, branch `m9/review-fixes`. No original-worktree source changes. No new feature, milestone scope change, authorization policy, journal format, or live signoff.

Sources: [working spec and agreed test seams](spec.md#testing-decisions), [FSD bounded application queries and no huge raw-log loads](../../docs/spec/0001-go-coding-harness/fsd.md#7-cli-first-required-tui-after-core), [shared application/broker ADR](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md), [workflow ticket](issues/10-review-workflow-and-commit-gates.md), [integration evidence](07-10-integration-evidence.md).

## SPEC P2 — bound `/workflow` reads

**Finding:** Rendering bounded ticket/gate lists did not bound input. `InspectWorkflowID` called `ExplainWorkflow` even for the held session, then reopened named workflow state and gates separately through `openLatestOrNamedInspection` / `load(true)`. Linked implementation gates had the same unbounded path.

**Disposition:** Current-session routing uses the existing shallow immutable inspection snapshot, with state/gates from the already-held journal under serialized controller ownership. The existing routing projection was moved inward and reused by CLI inspection, rather than duplicated. A narrow workflow inspection port loads each other journal **once**, using the existing `openBoundedInspection` private-file validation, frozen `SectionReader`, and **4 MiB per-journal cap**. A view reads at most the selected run and its active implementation: at most **8 MiB new raw input**. Oversize input reports `workflow inspection unavailable: inspection load limit exceeded`; it is not presented as an absent gate or complete truncated evidence. Existing ticket (100), gate (20), and profile display limits remain explicit.

Workspace identity verification remains in place for both held and other sessions, as does implementation-owner validation. CLI proposal/state inspection and all proposal mutation, stale-response, consent, review, and publication paths are unchanged. Opening a view still cannot advance the runner, resolve QA, approve a commit, authorize push, or dispatch inference.

**Red/green evidence:**

- Shared application tests in [`internal/app/workflow_inspection_test.go`](../../internal/app/workflow_inspection_test.go) cover a valid >4 MiB named journal, a valid >4 MiB active implementation, successful inspection of an already-held large journal, and preservation of loaded workflow/exact-gate evidence despite a >5 MiB externally changed raw suffix.
- Production entrypoint PTY [`TestTUIWorkflowUsesHeldSnapshotAndRefusesOversizedNamedJournal`](../../cmd/thras/tui_workflow_bounded_test.go) proves the held view never reloads that changed suffix, the other large journal explicitly refuses, neither view calls inference or appends evidence, and the terminal restores.
- Initial held and named tests failed before their respective changes. A subsequent sensitivity check restored the original `InspectWorkflowID` implementation (retaining only the new port's type declaration for compilation): **all three shared tests and the production PTY failed** for the intended behavior, then passed after restoration of the fix. No sensitivity changes remain.

## STANDARDS P3 — share tiny session presentation setup

**Finding:** Startup, saved-session selection, and provider selection duplicated route/workspace/mode/capability and safety notices; the provider branch omitted the managed-worktree notice.

**Disposition:** [`presentSession`](../../internal/presentation/tui/session_setup.go) is a small presentation-only helper used at all three sites. It consistently displays the pinned provider/endpoint/account/model identity, workspace, edit mode, unknown outcomes/no-replay warning, shared `VerifyCodeMode` fallback, Git-boundary warning, and managed-worktree notice when applicable. Startup and saved-session selection now include the pinned account in their route banner too.

Fresh versus resumed labels/messages stay explicit at each caller. Fresh/resume config construction, candidate acquisition before releasing ownership, account-drain guards, and invocation-only auto-write grants are untouched. In particular, provider selection still constructs a NEW session without inherited auto-write; saved selection still constructs an explicit resume invocation without fresh grants. Existing plain/linked-workspace validation is not broadened.

**Evidence:** The existing production provider-selection PTY was extended to assert the pinned account in the resumed route banner; it failed before the helper and passed afterward. [`TestTUISessionSetupKeepsManagedNoticesAcrossEntryAndSwitch`](../../cmd/thras/tui_session_setup_test.go) proves managed-worktree and Git notices on startup and saved-session handoff, mode reset from auto-write to per-edit approval, return to the direct checkout, then NEW provider-session identity/Git warning/per-edit mode with unchanged saved evidence and Git workspace. Existing unknown-outcome, Code Mode fallback, provider/account, resume, and auto-write regression tests also pass in the full suite.

## Verification

Commands below ran through `rtk proxy sh -c` in the fix worktree, with deterministic local fixtures/transports only. Logs remain outside Git under `/tmp/m9-review-*.log`; no new log files are included in the source/document diff or commit.

| Command / check | Result | Local log |
| --- | --- | --- |
| `go test ./internal/app -run TestHeldWorkflowInspectionUsesLoadedSnapshot -count=1 -timeout=60s` | Red before held-read fix; green after | `red-held`, `green-held` |
| `go test ./internal/app -run TestNamedWorkflowInspectionRefusesLargeJournal -count=1 -timeout=60s` | Red before cap; green after | `red-bounded`, `green-bounded` |
| Original workflow implementation sensitivity: `go test ./internal/app ./cmd/thras -run 'Test(HeldWorkflowInspection\|NamedWorkflowInspection\|WorkflowInspectionRefuses\|TUIWorkflowUsesHeld)' -count=1 -timeout=60s` | Expected four behavioral failures, including production PTY; fix restored | `red-workflow-sensitivity` |
| `go test ./internal/app ./cmd/thras -run 'Test(HeldWorkflowInspection\|NamedWorkflowInspection\|WorkflowInspectionRefuses\|TUIWorkflowUsesHeld)' -count=1 -timeout=90s` | Pass | `workflow` |
| `go test ./cmd/thras -run '^TestTUIProviderSelectionCreatesPinnedSessionWithoutInheritingAutoWrite$' -count=1 -timeout=60s` | Red on missing resumed pinned account; green after shared setup | `red-setup`, `green-setup` |
| `go test ./cmd/thras -run 'TestTUI(SessionSetup\|WorkflowUsesHeld\|ProviderSelectionCreates)' -count=1 -timeout=90s` | Pass | `setup-pty` |
| `go test -race ./internal/app ./cmd/thras -run 'Test(HeldWorkflow\|NamedWorkflow\|WorkflowInspection\|TUIWorkflow\|TUISessionSetup\|TUIProviderSelectionCreates\|TUISessions)' -count=1 -timeout=300s` | Pass; app 4.931s, production CLI/PTY 113.169s; no race report | `targeted-race` |
| Final query race: `go test -race ./internal/app ./cmd/thras -run 'Test(HeldWorkflowInspection\|NamedWorkflowInspection\|WorkflowInspectionRefuses\|TUIWorkflowUsesHeld)' -count=1 -timeout=120s` | Pass after final held-workspace verification audit; app 3.879s, CLI/PTY 7.025s | `final-query-race` |
| `go test ./... -count=1 -timeout=600s` | Pass twice; CLI/PTY package 206.851s initially, 203.833s on final source; all packages green | `full-suite`, `final-full-suite` |
| `go test ./internal -count=1 -timeout=60s` | All boundary guards pass | `boundaries` |
| `git diff --check` | Pass | `diff-check` |
| `go vet ./...` | Eight previously documented unkeyed-literal diagnostics in unchanged `codeintel/results.go`, `session/workspace.go`, `session/worktree.go`; not a clean default-vet pass | `vet` |
| `go vet -composites=false ./...` | Pass | `vet-restricted` |

An earlier broader race command (`./internal/app ./internal/infrastructure/session ./internal/infrastructure/sessionruntime ./cmd/thras`, pattern `Test(TUI|HeldWorkflow|NamedWorkflow|WorkflowInspection|M6Workflow|M6Ticket|M6Commit)`, `-count=1 -timeout=300s`) exhausted its aggregate 300s deadline while running an existing TUI test. It is **not a pass**, and is retained in `focused-race`; no race diagnostic appeared. The narrower, relevant race run above completed. macOS race linking emitted the known `LC_DYSYMTAB` toolchain warnings.

## Limits and handoff

- This fixes the two review findings; it does not independently approve its own implementation or close M9.
- No live account access, inference, private evaluation, release-binary preflight, internal macOS real-task acceptance, or pilot authorization was attempted or implied. Tickets 11/12 remain separate.
- After the fix commit, merge the latest local `integration/m9-full-screen-tui` into **this** branch, never the reverse or into the original worktree. Report the resulting commit/merge status with the handoff.
