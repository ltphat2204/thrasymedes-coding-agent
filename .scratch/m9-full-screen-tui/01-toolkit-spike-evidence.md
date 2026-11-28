# Ticket 01 — macOS Bubble Tea spike evidence

Status: demonstrated; retain Bubble Tea · Revision: 1.0

Scope: [ticket 01](issues/01-spike-bubble-tea-on-macos.md), implementing the toolkit probe from the [working spec](spec.md). This is preparatory evidence for [M9](../../docs/milestones/0011-full-screen-tui.md), **not** fulfillment of [M9-AC-01 or M9-AC-02](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui). No live inference, account actions, core session/runtime changes, or pilot authorization.

## Candidate and execution environment

- Worktree: `/tmp/thras-m9-01`; branch: `m9/01-toolkit-spike`.
- Starting HEAD and integration tip both `76a19d314bd0c9d6da79e03d06ee90737da289db`.
- Actual host: macOS **26.6.2**, build **25G83**, Darwin **25.6.0**, arm64.
- Toolchain: `go version go1.25.5 darwin/arm64`.
- Dependency pins: Bubble Tea **v1.3.10**, Bubbles **v0.21.0**, x/ansi **v0.10.1** in [go.mod](../../go.mod). `creack/pty` drives the kernel PTY; `hinshun/vt10x` independently interprets rendered screen output.
- Actual automated macOS PTY runs, not a claimed manual GUI-terminal inspection. Child stdin/stdout/stderr are the slave of a real controlling terminal (`Setsid`/`Setctty`); `TERM=xterm-256color`, `NO_COLOR=1`.
- Evidence recorded 2026-11-28 UTC. The commit containing this record pins the implementation and tests; no other worktree was modified.

## Agreed seam and TDD record

The confirmed seam was the standalone offline executable through a real macOS PTY: keys, rendered screen, simulated streaming, scrolling, resize and restoration. It catches toolkit/terminal behavior, deliberately not shared application or Tool Broker integration.

Vertical red→green cycles were run through [`evals/tui-spike/main_test.go`](../../evals/tui-spike/main_test.go):

1. `TestComposerAndNormalExitRestoreTerminal`: red because the executable did not exist (`no non-test Go files`); green after adding the minimal composer/transcript/status probe and normal exit.
2. `TestStreamingKeepsComposerUsable`: red `timed out: simulated 001`; green after finite, numbered simulated output was added outside the presentation component.
3. `TestScrollbackStaysPutWhileStreaming`: red `timed out: you: scroll`, with only the latest output visible; green after routing scroll keys to the viewport and preserving a scrolled viewport on append.
4. `TestResizeRetainsTranscriptAndDraftDuringStream`: red because the long original line was clipped and `tail-marker` vanished at 44 columns; green after reflowing retained text on resize.
5. The existing package-boundary test correctly rejected the new external toolkit imports. A positive guard fixture failed first; the exact four toolkit imports were then allowed only in `internal/presentation/tui`, with negative fixtures retaining the application/other-presentation/vendor boundaries.

Interruption tests exercise the toolkit's existing cleanup path. Their first run revealed that SIGINT returns `ErrInterrupted` (exit 1), unlike Ctrl-C/normal/SIGTERM (exit 0); the test expectation now records that behavior rather than masking it. An initial repeat run also exposed an over-specific test expectation for exactly status frame 060: Bubble Tea may coalesce intermediate renders. The assertion now accepts an advancing 060–079 status range while checking that the earlier transcript and draft remain onscreen. All three subsequent race-enabled repetitions passed.

## Observed terminal behaviors

| Acceptance part | Actual test and observation |
|---|---|
| Keyboard/composer + compact layout | `TestComposerAndNormalExitRestoreTerminal`: typed `hello spike`, saw `> hello spike`, submitted and saw `you: hello spike`, then typed a second draft. |
| Simulated streaming without losing input | `TestStreamingKeepsComposerUsable`: saw chunk 001, edited a draft, then saw chunk 010 and the same draft while output continued. Output is a deterministic 80-chunk local fixture, with no provider. |
| Scroll during streaming | `TestScrollbackStaysPutWhileStreaming`: at chunk 030 pressed Page Up, saw the original input/chunk 001 and draft, observed stream advancement into 060–079 without stealing scrollback, then End showed chunk 080 and Home showed the original input/chunk 001. |
| Resize without transcript/draft reset | `TestResizeRetainsTranscriptAndDraftDuringStream`: during output changed the real PTY from 80×24 to 44×12, verified the wrapped long original line's `tail-marker` and composer/status in the final two rows, allowed streaming to finish, navigated to chunk 080 and original text, then expanded to 100×30 and verified the complete original line and unchanged draft. |
| Normal and interrupted restoration | Every scenario first proves terminal state changed into raw mode. On exit tests assert exact pre/post terminal-state equality via the PTY master, alternate screen leave (`CSI ?1049l`), cursor-show after leave (`CSI ?25h`), and bracketed-paste disable (`CSI ?2004l`). `TestInterruptRestoresTerminalDuringStream` separately sends the Ctrl-C byte, actual SIGINT, and actual SIGTERM after visible chunk 003. All return within the timeout with the recorded exit codes and restored state. |

## Commands and results

Run from `/tmp/thras-m9-01`, all using `rtk`:

- `rtk go test ./evals/tui-spike -count=1 -v`: **pass**, five top-level tests / seven terminal scenarios (including the three interruption subtests).
- `rtk go test -race ./evals/tui-spike -count=3 -v`: **pass**, all seven scenarios on each repetition. The test runner prints `spike binary race instrumentation: enabled` and also builds the actual child executable with `-race`. [Captured final repeat log](evidence/01-spike-race.log).
- `rtk go test ./internal -run TestPackageBoundar -count=1`: **pass**, including real-source guard and positive/negative guard sensitivity. [Captured guard log](evidence/01-boundaries.log).
- `rtk go test ./... -count=1`: **pass**, full deterministic repository suite. `cmd/thras` passed in 173.630s; `evals/tui-spike` passed in 10.473s. [Captured package results](evidence/01-full-suite.log). Existing opt-in/live gates were not enabled or claimed.
- `rtk go vet ./evals/tui-spike ./internal/presentation/tui`: **pass**.
- `rtk git diff --check`: **pass**.

## Toolkit decision and handoff

**Retain Bubble Tea** for ticket 02: the specified keyboard, transcript-first layout, simulated streaming, scroll/resize and terminal-restoration criteria were demonstrated on the actual macOS PTY. No concrete failing toolkit behavior requires evaluating an equivalent. [Probe run instructions and API limits](../../evals/tui-spike/README.md).

Only the small [`tui.Screen`](../../internal/presentation/tui/screen.go) component is reusable: transcript, composer, status, scroll, reflow, and a `Submitted` message. The [offline probe](../../evals/tui-spike/main.go) owns the fixture timer and its own exit policy. Neither is a new agent loop. Application/Tool Broker integration, active-turn cancellation semantics, untrusted text sanitization, bounded large histories, approvals, non-TTY production handling and account operations remain later-ticket work. Do not carry the probe's unconditional Ctrl-C quit policy into an active application turn.

No blocker for ticket 01 or the next offline slice. No manual emulator-matrix, SIGKILL/panic/suspend, other-OS, production TUI, or real-task acceptance is asserted. M9-AC-01 and M9-AC-02 remain pending and require separately authorized intended-build acceptance.
