# Ticket 03 — Stop without leaving the session

Status: demonstrated offline · Revision: 1.1 · Recorded: 2026-11-28 UTC

Scope: [ticket 03](issues/03-stop-active-turn.md), [working spec](spec.md), [shared lifecycle ADR](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md). This is deterministic implementation evidence, **not M9-AC-01/02 signoff, a release-binary preflight, live inference/account authorization, or pilot authorization**.

## Recovery, candidate and seam

- Worktree `/tmp/thras-m9-03`, branch `m9/03-stop`, starting HEAD `e161141439de4f5431c17b59a2c49f8bf01f2fb0` (ticket 02 integration). Recovered the previous agent's uncommitted `model.go`, `tui_stop_test.go`, ticket claim, and original red/green logs without discarding them. The commit containing this record pins the resulting source/tests. Integration reconciliation is recorded in the ticket answer.
- Host: macOS 26.6.2 / build 25G83, Darwin arm64; Go 1.25.5 darwin/arm64. Toolkit and terminal profile unchanged from [ticket 02](02-stream-review-evidence.md): Bubble Tea, `TERM=xterm-256color`, 80×24 controlling PTY, isolated HOME/state/config, independent `vt10x` screen interpretation.
- Used the existing original-repository Graphify graph for fixture/lifecycle navigation and verified current source, including `internal/usecase/session`, `internal/infrastructure/broker/check.go`, and the existing CLI check-process fixtures. The graph predates the architecture move; no graph was regenerated or committed.
- Approved primary seam: **production CLI/TUI entrypoint through a real PTY with deterministic provider transport**, plus independent real-process readiness/exit, filesystem bytes, journal receipts, and OS flocks. This is the test executable running production dispatch, not a separately pinned release executable. No reducer/private-method mocks, production test-provider switch, second agent loop, or inference fallback was added.
- Provider traffic stays at the existing allowlisted test transport / isolated HTTP server. Tests use a plain-directory disposable workspace: the existing Git-backed project-check prohibition is not weakened. No live inference, account operations, or private evaluation inputs were used.

## Behavior and implementation boundary

`Ctrl-S` cancels only the active turn's child context. The application/presentation lifetime, bridge, transcript, composer draft, and shared session remain open. Stop at idle is harmless, repeated Stop is idempotent, and a pending exact-action review (including reason editing) is canceled rather than approved. Approval messages arriving after Stop cannot regain focus or authorize an effect.

The UI reports **stopping** after the request and stays there until the shared `Session.Turn` actually returns its terminal result. It does not surrender the session journal, close shared resources under a running turn, infer completion from a signal, or dispatch another turn automatically. The outcome remains in the transcript; an explicit fresh instruction can run in the same session. The existing reliable final-message drain and joined shutdown from ticket 02 are retained.

Ctrl-D/C and actual SIGINT/SIGTERM request cancellation first, wait for core completion, then close and restore the terminal. The only production code changes are in `internal/presentation/tui/model.go`; the README documents the key and its limits. Broker cancellation, command admission, journal format, lease policy and application lifecycle are unchanged.

## Deterministic cleanup window

The recovered check test already proved real process-group cancellation and Stop-and-stay, but cancellation could finish before a `stopping` frame was observable. The new **test-only** `TestTUIStopDrainProcess` fixture starts the existing real `hold` check and an independent detached pipe holder. Both publish readiness and hold independent OS flocks.

After Stop kills the actual check group, the detached holder deliberately retains the output pipe. This uses the existing shared check runner's bounded pipe-drain window (one second); it does not block a fake core or mock cleanup. Before explicitly releasing that holder, tests observe all of:

1. The screen says `stopping`, not idle or finished, and the TUI process remains alive.
2. The ordinary check child has really exited (its flock is available), and its pre-cancellation marker remains unchanged: cancellation did not roll back effects.
3. The workspace mutation lease is **still held** while core drains; no `tool.completed` or `task.finished` receipt exists yet.
4. Releasing the holder closes its pipe/lock; only then does the core report cancellation/stopped and release the workspace lease.

The detached holder is solely a bounded drain fixture, not a claim that process-group cancellation kills arbitrary escaped descendants. It is explicitly released and checked by the test and its cleanup, closes descriptors before the race runtime's delayed exit, and has a 14-second safety bound. The fixture fails if it misses the bounded core-drain window rather than accepting a late stopping frame. No arbitrary sleep is used to try to catch the transient UI state.

## Red → green and observable assertions

- Preserved [original red](evidence/03-red-stop.log): Ctrl-S was ignored; the active check remained running and `task.finished: stopped` never appeared. Preserved [original green](evidence/03-green-stop.log) after adding turn-only Stop. These are the predecessor's genuine before/after logs, not reconstructed failures.
- Added the independently controlled drain fixture and focused-review/exit scenarios, then ran the [first expanded check](evidence/03-drain-check.log). No additional production lifecycle mechanism was required.

| Test | Independently checked behavior |
|---|---|
| `TestTUIStopCancelsActiveCheckAndStaysInSession` | Waits for real ordinary-child and pipe-holder readiness and verifies child/workspace locks are held before Stop. Idle Stop and repeated Stop do not exit. Screen shows stopping while the check has exited but core still holds the workspace lease and has no terminal receipt. After pipe release, durable check cancellation and stopped task exist; only the active call started, not the later offered call. Workspace lease releases, marker persists, draft survives. A competing CLI controller cannot acquire the still-owned journal. Only Enter on a fresh instruction dispatches the next request, which completes in the same saved session. |
| `TestTUIExitWaitsForCanceledCheckDrain` | Ctrl-D, Ctrl-C, actual SIGINT, and actual SIGTERM each cancel an independently ready check, show stopping while core drains, and cannot exit/claim completion early. After release, terminal restoration succeeds, workspace lease releases, durable cancelled/stopped receipts exist, no later call starts, and a separate CLI open with no input can acquire the session journal. |
| `TestTUIStopCancelsFocusedApprovalWithoutApplyingOrExiting` | Ctrl-S during reason entry cancels the exact pending review; a late `y` cannot approve. Workspace bytes remain the original user bytes; receipt says cancelled/stopped with no tool start. The TUI stays open until explicit exit and restores the terminal. |

All PTY cases verify raw-mode entry and exact before/after terminal-state equality, alternate-screen leave, cursor-show and bracketed-paste disable. The harness joins its reader and process. Durable receipts and workspace/process/lease evidence are checked outside the TUI; production presentation does not parse the journal.

## Verification

Commands executed in `/tmp/thras-m9-03`, with the required `rtk` prefix (raw logs captured via `rtk proxy sh -c`):

- `go test ./... -count=1`: **pass**; `cmd/thras` 183.689s, including existing CLI/JSONL, application, broker, legacy journal/recovery, architecture, and toolkit tests. [Full-suite log](evidence/03-full-suite.log).
- `go test -race ./cmd/thras -run '^TestTUI' -count=3 -v`: **pass**, including all existing production TUI regressions and new Stop/exit cases; 187.501s. [PTY race log](evidence/03-pty-race.log). No race reports; Darwin linker warning, if present in the raw log, is not a race finding.
- `go test ./cmd/thras -run '^TestTUI(Stop|ExitWaits)' -count=10 -timeout=90s -v`: **pass**, final Stop/drain/review cases repeated ten times; 14.553s. [Repetition log](evidence/03-stop-repeat.log).
- `go test -race ./internal/app -run '^TestSessionAPICancelsActiveCheckWithoutTerminal$' -count=3 -timeout=60s -v`: **pass**, shared terminal-free cancellation regression; 2.112s. [Shared Stop race log](evidence/03-shared-stop-race.log). Darwin emitted the known `LC_DYSYMTAB` linker warning; no race report.
- `go test ./internal -run TestPackageBoundar -count=1`: **pass**. [Boundary log](evidence/03-boundaries.log).
- `go vet ./internal/presentation/tui ./cmd/thras`: **pass** (empty [vet log](evidence/03-vet.log)).
- `git diff --check`: **pass**.

## Handoff and limits

No blocker for the Stop-and-stay implementation. **Interrupted-start / unknown-outcome display and no-replay on TUI reopen are demonstrated separately by completed [ticket 04](issues/04-resume-session-by-id.md) and its [resume/no-replay evidence](04-resume-evidence.md), now merged into integration; they are not claimed as demonstrated by these Stop tests.** This ticket proves known cancellation completion, retention of the session lease while staying open, and release after orderly exit. It does not synthesize an interrupted journal, duplicate ticket 04's no-replay fixture, or reinterpret an unknown result as cancellation/success.

Pinned release-binary preflight (ticket 11), real-task M9 acceptance (ticket 12), auto-write, and remaining views remain outside this change. No ATS or milestone scope/status was changed.
