# M9-10 — Workflow status and exact commit gates

Status: offline implementation verified; M9 internal acceptance remains pending.

## Recovery and scope

Recovered the existing uncommitted implementation in `/tmp/thras-m9-10` on
`m9/10-workflow`, starting at `cc96237`. Preserved the existing production and
test changes. All implementation, evidence and tracker writes stayed in this
worktree; the original integration worktree was not modified.

Sources: [ticket 10](issues/10-review-workflow-and-commit-gates.md),
[working spec](spec.md), [reviewed Git proposals](../../docs/adr/0005-gate-git-actions-on-reviewed-proposals.md),
[shared application boundary](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md).
This is implementation evidence, not [M9 acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).

## Behavior and boundaries

- `/workflow` inspects the current session; `/workflow RUN_ID` selects recorded
  work in the same workspace without opening a ticket runner as a conversation
  or continuing it. The local command is advertised by `/help`.
- The shared `InspectWorkflowID` projection supplies the recorded profile,
  up to 100 ticket statuses, the latest alignment gate, up to 20 non-finished
  human-gate summaries and the exact commit gate. Planned tickets are explicitly
  not execution evidence; oversized profile display and truncated ticket lists
  are labelled. Active implementation gates are resolved through their owning
  ticket run. Presentation does not parse journals or own Git validation.
- `r` opens the complete immutable proposal, including action bytes, gate ID,
  fingerprint, expiration, attributable patch, candidate tree/message and
  historical-check limitations. Existing bounded/navigable approval rendering
  is reused. Until the whole review is inspectable, approval is unavailable.
  `y`/`n` work only in the exact review; Enter on the status screen does not
  approve. Tab focuses a local-only optional reason, where y/n are text.
- Shared `ResolveCommit`/`ResolveWorkflowCommit` require a matching pending gate,
  fingerprint, kind, action and expiry. The current journal stays held. Selected
  ticket work acquires the runner and implementation journals without releasing
  the current controller, validates ownership, and uses the same commit helper
  as the CLI. It never runs the next ticket or approves QA.
- `commitProposalHeld` is the extracted existing CLI implementation, with an
  initial context-cancellation check. Attribution/review pinning, checkout and
  file freshness, mutation locking, candidate verification and durable
  decision/start/outcome handling remain shared. No second authorization engine
  or journal format was added.
- Commit resolution runs off the UI loop with the existing Stop/exit/join
  lifecycle. Browsing/resolution refuse active turns, closing and pending tool
  reviews. Push is still CLI-only and requires its distinct proposal.

## Agreed seams and independent results

The retained tests exercise the production CLI/TUI dispatch through a real PTY
with deterministic HTTP provider fixtures and disposable Git repositories, plus
held-session application APIs. Git HEAD/index/workspace bytes and durable
journals are independently inspected, not inferred from UI claims.

| Test | Observable result |
| --- | --- |
| `TestTUIWorkflowInspectionDoesNotAdvanceCommitGate` | Reopen, inspect, status-screen y/Enter and exit leave HEAD, index, journal and pending proposal unchanged; no inference. |
| `TestTUIWorkflowRunShowsTicketsAndCommitsOnlySelectedGate` | A real two-ticket CLI run pauses with first active, second waiting and QA pending. `/workflow RUN_ID` displays those statuses and QA identity. Exact approval commits only `work.txt` in the selected implementation. Runner bytes remain identical, QA remains pending and no dependent work/inference starts. |
| `TestTUIWorkflowExactReviewDenialUsesHeldSession` | Denial durably rejects only that proposal without changing HEAD/index; a competing CLI resume is still refused while the TUI owns the session. |
| `TestTUIWorkflowExactApprovalCommitsOnlyReviewedWork` | Before full review, y is inert; optional reason `yn` is not consent. Exact approval creates one commit with the expected parent, message and `work.txt` bytes, preserving unrelated staged, unstaged and untracked work. Exactly one decision/start/finish is added, no next task starts, and reopening the finished gate does not replay it. |
| `TestTUIWorkflowStaleReviewedApprovalNeverChangesHeadIndexOrGate` | External index change, HEAD change and reviewed-file drift each refuse approval, preserving the externally changed HEAD/index and the pending journal/gate. |
| `TestTUIWorkflowEditConsentAndPushInputCannotAuthorizeCommit` | Prior edit consent with no commit proposal, workflow push input and unknown `/push` cannot mutate Git or journal or reach inference. |
| `TestHeldWorkflowCommitRejectsMismatchedCrossActionExpiredAndCanceledResponses` | Fingerprint, gate ID, action kind/bytes, expiry and previous-status mismatches reject both approval and denial. Canceled, actually expired and superseded proposals cannot change HEAD/index. |

## Commands actually rerun during recovery

Run from `/tmp/thras-m9-10`, through `rtk proxy sh -c`. Logs are committed under
[`evidence/`](evidence/). Timings are package times, not performance claims.

| Command | Result / evidence |
| --- | --- |
| `go test ./cmd/thras ./internal/app -run 'TestTUIWorkflow\|TestHeldWorkflowCommit' -count=1 -timeout=180s` | PASS, 16.539s / 2.604s. [Recovery run](evidence/10-recovered-workflow.log). |
| `go test -race ./cmd/thras ./internal/app -run 'TestTUIWorkflow\|TestHeldWorkflowCommit' -count=1 -timeout=240s` | PASS, 72.609s / 4.051s. [Race run](evidence/10-workflow-race.log). macOS linker emits LC_DYSYMTAB warnings; no race failure. |
| `go test ./internal -count=1 -timeout=120s` | PASS, 0.675s. [Architecture/boundaries](evidence/10-boundaries.log). |
| `go test ./cmd/thras ./internal/app ./internal/infrastructure/session ./internal/infrastructure/sessionruntime ./internal/presentation/tui ./internal/usecase/session -run 'Test.*(Commit\|Workflow\|Gate)' -count=1 -timeout=240s` | PASS across packages with matching tests; presentation/usecase packages have no tests. [Related regression](evidence/10-related-regression.log). |
| `go test ./cmd/thras -run TestTUI -count=1 -timeout=240s` | PASS, 24.670s. Entire existing production TUI slice, including shared long-review/too-small and Stop/resume coverage. [TUI regression](evidence/10-tui-regression.log). |
| `go vet ./cmd/thras ./internal/app ./internal/infrastructure/session ./internal/infrastructure/sessionruntime ./internal/presentation/tui ./internal/usecase/session` | FAIL: four existing unkeyed-literal diagnostics in unchanged `infrastructure/session/workspace.go` and `worktree.go`. [Raw diagnostics](evidence/10-vet.log). This is not a clean vet claim. |
| Same vet command with `-composites=false` | PASS. [Restricted vet](evidence/10-vet-no-composites.log); does not replace the failed default vet above. |

`git diff --check` and `gofmt -l` on the changed/new Go files were clean.

The recovery handoff reports that a previous aggregate `-count=3` attempt timed
out, followed by a passing `-count=1` rerun. That earlier aggregate timeout is not
counted as success. Its original log and any original red-stage logs were not
present in the recovered worktree, so this record does not invent their output
or claim to have observed their original execution. The recovery commands above
are new, observed results.

## Integration handoff and limits

- Do not wait for ticket 08. Its `accountAction` field is not present in the
  integration base used for these runs. When the merger combines 08 and 10,
  add `m.accountAction != nil` to **both** `browseWorkflowRun` and
  `resolveWorkflowCommit` entry guards and add a production-PTY regression for
  workflow view/effect refusal during an in-flight account action. This overlap
  is not claimed tested or implemented on this branch.
- Full latest-integration suite is intentionally deferred to the merger. The
  focused commands above do not establish a full-suite pass.
- No live inference, real sign-in/out, private evaluation or acceptance attempt
  was performed. No pinned release-build/macOS real-task acceptance or pilot
  readiness is claimed; tickets 11/12 and M9-AC-01/02 remain separate.
