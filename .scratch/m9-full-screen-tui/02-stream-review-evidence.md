# Ticket 02 — production streaming and exact review evidence

Status: demonstrated offline · Revision: 1.0 · Recorded: 2026-11-28 UTC

Scope: [ticket 02](issues/02-stream-chat-and-review-actions.md), [working spec](spec.md), [M9 milestone](../../docs/milestones/0011-full-screen-tui.md), [ATS](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui), [FSD §7](../../docs/spec/0001-go-coding-harness/fsd.md#7-cli-first-required-tui-after-core). **Not M9-AC-01/02 signoff, live inference authorization, or pilot authorization.**

## Candidate, navigation and seam

- Worktree `/tmp/thras-m9-02`, branch `m9/02-stream-review`. Starting HEAD and integration tip `6c66bdd` (ticket 01 merge). Integration ancestry was checked before claiming the ticket. The commit containing this record pins the implementation/tests; final integration-tip reconciliation is recorded in the ticket answer.
- Actual host: macOS 26.6.2 / build 25G83, Darwin arm64; Go 1.25.5 darwin/arm64. Toolkit pins are unchanged from [ticket 01](01-toolkit-spike-evidence.md).
- Used the original repository's existing Graphify graph first for entrypoint/approval/output/test-fixture relationships, then verified current source. The graph is pre-refactor; current shared lifecycle is `internal/usecase/session`, concrete adapters are composed in `cmd/thras/main.go`, and presentation is under `internal/presentation/`. No new graph was needed or saved.
- Approved primary seam: [`cmd/thras/tui_test.go`](../../cmd/thras/tui_test.go) drives the **production entrypoint and TUI** through a real controlling macOS PTY (stdin/stdout/stderr on the slave). Existing test-only `scriptedTransport` permits only the OpenAI API origin and rewrites requests to an isolated deterministic HTTP server. Real provider adapter, shared session lifecycle, broker, filesystem mutations, subprocesses and private journal are exercised. No production test-provider environment switch or live fallback was added.
- This executes the Go **test executable**, including the production dispatch, with transport injection. It is not a separately pinned release-binary preflight; that provenance work belongs to ticket 11. `-race` instruments both the test runner and its subprocess (the same executable). TERM is `xterm-256color`; HOME/state/config are isolated. `vt10x` independently interprets rendering. No live model/account calls, account changes, or private evaluation fixtures were used.

## Implementation boundary

`thras tui` calls shared `Open`, verifies Code Mode via the shared capability API, and runs `Session.Turn` outside Bubble Tea's UI loop. It joins active work before `Close`. The bridge retains at most **32** queued presentation messages and **16 KiB** in each adjacent transient delta batch. Typed responses, decisions, tool results and the returned final event/outcome wait for capacity; turn cancellation does not cancel their drain. If the terminal fails entirely, a separate presentation-lifetime cancellation releases blocked producers before joining the worker. No journal parsing, second agent loop, provider implementation, authorization policy or shared event bus was added.

Live text may coalesce/cap, with a notice, complete typed response fallback, and `Outcome.Text` fallback if a failed/canceled stream has no final response. Coalescing/omission state is flushed and reset at turn completion. The screen joins split text fragments without inventing newlines and preserves scrollback/drafts on reflow. CLI and TUI now share the exact pre-existing control/bidi escaping function in `domain/textsafe`; CLI formats and decision policy are unchanged.

Approvals are one-shot channels tied to the immediately preceding typed request ID and callback context. They require explicit Ctrl-R review focus. The full exact quoted replacement or configured argv plus warning is retained separately (up to 128 KiB); an oversized callback returns Unavailable. Long reviews are navigable and approval stays disabled until their end has been reachable. Tiny, stale-layout or canceled reviews cannot approve. Shared executor context, mutation lease and workspace-freshness checks remain authoritative. No arbitrary shell tool was added.

Optional reasons are **local-only presentation annotations**, explicitly labeled in the UI and README; the existing shared callback has no reason field. Reasons neither enter the model conversation nor imply extra authority or a new durable approval schema. Enter/Tab exits reason editing without choosing a decision. They are not claimed as persistent audit reasons.

## Red → green and review

Vertical slices were run before expanding coverage:

1. [Entrypoint red](evidence/02-red-entrypoint.log): PTY saw CLI usage, not a TUI. Added production dispatch, Open/Turn/Close ownership, composer and final outcome rendering; streaming/restoration passed.
2. [Approval red](evidence/02-red-approval.log): broker returned `unavailable`, no exact review existed. Added request-bound review, explicit focus, optional reason, approval/denial. Actual first edit applied; second denial did not start a tool.
3. Scroll/resize test exposed inserted newlines between `split` and ` stream`. Added `Screen.AppendDelta`; sticky scrollback, draft preservation and terminal-control escaping passed.
4. Long review test exposed a real resize/input race: `y` could reach the old layout before SIGWINCH. Query the actual terminal dimensions at focused input, refuse mismatched layout and update its dimensions. The test now proves unchanged bytes at 18×4, then exact approval after restoring 80×24.
5. Guard positive fixture and real-source check rejected `x/term`. Added an exception only for `internal/presentation/tui/run.go`, with negative fixtures for another TUI file and use case. No broad external dependency exception.
6. Command test exposed missing check status in the transcript. Added typed check status/exit/signal rendering; denied command produced no marker, approved command wrote the exact literal argv value.
7. [Pressure red](evidence/02-red-pressure.log): a paused PTY consumer and 3,000 deltas had no indication of omitted live text. Added bounded adjacent coalescing and reliable notice. [Final-response red](evidence/02-red-final-response.log) then exposed missing authoritative final text; now the complete typed response remains inspectable. An earlier 8,000-delta fixture exceeded the provider's existing 1 MiB wire cap and correctly failed before tools; the retained pressure fixture is below that cap.
8. Independent read-only review identified a P2: capped stream + failure without `model.response` lost the tail and could retain coalescing state. [Regression red](evidence/02-red-failed-stream.log) sends one 20 KiB delta with `LOST-TAIL-SENTINEL`, then closes without completion. Fixed terminal `Outcome.Text` fallback, coalescing reset, and final omission-notice flush. The failed turn retains the sentinel and a fresh second turn completes. Full suite and race repetitions were rerun after this fix.
9. Review/refactor extracted the identical CLI/TUI sanitizer, separated the bounded bridge, and made the PTY harness join its reader/process goroutines. No later-ticket features were added.

## Observable evidence

| Test | Independently checked behavior |
|---|---|
| `TestTUIStreamsProductionTurnAndRestoresTerminal` | Real production dispatch streams deterministic text; final task status visible. |
| `TestTUIFailedStreamRetainsCappedTailAndAllowsFreshTurn` | Failed stream with no final response retains text beyond live-preview cap; fresh next turn completes. |
| `TestTUICompletedResponseWithoutDeltasIsVisible` | Completed-response-only provider output is visible through the existing adapter. |
| `TestTUIStreamScrollResizeAndSafeOutput` | Scroll while 80 chunks stream, resize 80×24 → 44×12 → 100×30; original text/draft remain; one provider request only. Split OSC-52, BEL, CR and bidi controls appear as escaped text, never raw injection. |
| `TestTUIExactFocusedApprovalAndDenial` | Composer `yn` + Enter does not approve; exact pre/postimage bytes visible. Tab reason treats letters as text; Enter doesn't decide. One edit applied, second denied; a late `y` is only a composer draft. Durable decisions are approved/denied; only the first tool starts; reason absent from journal/model history. |
| `TestTUIBackpressureRetainsDecisionsAndTerminalOutcome` | Actual PTY reader is stalled while 3,000 × 101-byte deltas stream. Provider finishes under existing cap; coalescing notice and authoritative final answer visible. Denial/approval and final outcome survive; denied bytes absent, approved bytes present. |
| `TestTUILongReviewAndTooSmallRefusal` | ~13 KiB complete pre/postimage review is paged, with identifiable beginning/end. Early `y` cannot edit; 18×4 cannot authorize; after resize, exact full proposal applies. |
| `TestTUIStaleAndCanceledRequestsNeverApply` | User sentinel replaces reviewed bytes before approval; stale refusal preserves it. Ctrl-D followed by stale `y`, and actual SIGTERM, both preserve original bytes. No tool start; terminal outcome durable. Separate CLI resume opens successfully afterward, proving session writer lease release. |
| `TestTUIReviewsAllowedCommandAndDenialCannotStartIt` | Exact configured argv/warning visible; denied command leaves no marker. Separately approved matching call starts real subprocess and writes exact literal marker; typed check status shown. |
| `TestTUIExitJoinsActiveCommandBeforeRestoringTerminal` | Wait for real child readiness/lock before exit. Exit cancels process group, preserves prior marker, releases actual child lock, records cancelled check and stopped task, and never starts later call. This is exit cleanup, not ticket 03 Stop-and-stay. |
| `TestTUIUnreviewableEditNeverOffersApproval` | >8 KiB proposal rejected by shared broker before approval/start, no change. |
| `TestTUINoTTYDoesNotOpenSessionOrCallProvider` | Explicit line-oriented CLI guidance, nonzero exit, no saved session or inference. |

Every PTY scenario proves entry into raw mode and, after exit, exact before/after terminal-state equality, alternate-screen leave, cursor-show and bracketed-paste disable. Harness cleanup joins process and reader rather than abandoning them. The tests inspect actual workspace bytes and durable receipts outside the presentation; production TUI reads no journal.

## Final commands and results

Run in `/tmp/thras-m9-02`, all shell commands prefixed with `rtk`:

- `rtk go test ./... -count=1`: **pass**, including existing CLI/JSONL and toolkit regression. `cmd/thras` 170.810s. [Final full-suite log](evidence/02-full-suite.log).
- `rtk go test -race ./cmd/thras -run '^TestTUI' -count=3 -v`: **pass**, 12 top-level tests per repetition, 13 real PTY scenarios plus no-TTY per repetition; 119.634s. [Race log](evidence/02-pty-race.log). Darwin linker printed one `LC_DYSYMTAB` warning; no race detector reports or test failures.
- `rtk go test ./internal -run TestPackageBoundar -count=1`: **pass**, source and sensitivity guards. [Guard log](evidence/02-boundaries.log).
- `rtk go vet ./internal/presentation/tui ./internal/presentation/cli ./cmd/thras`: **pass**.
- `rtk git diff --check`: **pass**.

No blocker for ticket 02. Deferred: Stop-and-stay, resume/recovery UI, auto-write, slash-command views, account operations, pinned release preflight and separately authorized M9 internal acceptance. The current transcript is retained in memory for this invocation; this does not claim a bounded saved-history/session-query API or a terminal-emulator matrix. M9-AC-01 and M9-AC-02 remain pending.
