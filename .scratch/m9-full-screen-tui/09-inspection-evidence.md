# M9-09 — Read-only context, traces and child sessions

Status: deterministic implementation evidence; not M9 acceptance.

Branch/worktree: `m9/09-inspection` in `/tmp/thras-m9-09`, based on integration `cc96237`. Environment: macOS (`darwin/arm64`), Go `go1.25.5`. Production TUI entrypoint runs in the existing deterministic test-executable PTY harness with an allowlisted fake HTTP transport; this is not release-artifact or live-model evidence.

## Seams and source verification

Read AGENTS, tracker, TDD skill/tests/mocking, working spec, issue 09, glossary, ADR 0023 and `/tmp/thras-m9-exploration.md`. Queried the original worktree's read-only Graphify graph for context/trace/delegation implementations and verified current moved sources. No graph generation or original-worktree writes.

Approved seams: production CLI/TUI entrypoint through controlling PTY, plus shared session query APIs. No reducer/render-helper unit tests or presentation-side journal parsing. Claim precedes implementation in the ticket.

## Behavior and boundedness

- `/context`: shared `Session.InspectContext()` under the existing writer ownership, serialized with turns. Estimates loaded stored context including current guidance/schema; explicitly **not provider usage**, excludes a new instruction and dynamic per-turn evidence. Latest recorded response usage is separately labeled; missing fields remain unknown. Explicitly loaded skill selection is retained as bounded non-secret invocation metadata, not inferred from discovery. No selection means none in this invocation / historical selection unknown. Active MCP resources remain explicitly unknown; saved grants are not activity. Opening the view does not scan/load skills, connect MCP, authorize a grant, or resolve credentials.
- `/trace`: shared newest-first references, at most 20 per page. `/trace REFERENCE` opens only a direct tool start or Code Mode run in the selected session. Detail is at most 4096 UTF-8 bytes/page, including saved source, nested calls/results and Code Mode finish/reference. It excludes model envelopes/opaque continuation. Missing starts/results are unknown, never replayed. Invalid references, cursors, offsets and unbounded limits fail locally. `n`/`p` replace content and retain at most 64 prior cursors, not old output pages; PgUp/PgDn scroll within a page.
- `/agents`: independent shared valid-prefix snapshots work while the parent writer lock remains held, including during a turn. At most 20 admitted children are opened per page. Exact child identity, parent/task/workspace/route relationships are validated. An active controller is reported separately from recorded terminal outcome; no finish means unknown. Missing/unreadable child evidence means unknown controller and outcome, not inactive/successful. Queries never resume a child.
- Child journal loading is bounded independently of the returned projection: maximum 4 MiB/journal and 8 MiB total parent + selected children per page. Frozen section readers prevent concurrent appends from expanding the read. Oversized parent inspection refuses explicitly; over-budget/unreadable children remain unknown. Existing private-file/no-symlink validation remains in use.
- Held trace queries use a shallow immutable read snapshot instead of copying retained raw output bytes. The existing session open/context reconstruction still owns its existing journal/history loading; this ticket does not claim to bound original session-open memory. Context/trace views are idle-only to avoid racing mutable session/broker state. `/agents` can read during work; it is a point-in-time snapshot, not a live event subscription.
- All untrusted content uses the existing terminal text escaping. `Esc` uses ticket 06's local-view seam and returns to the transcript. Opening/paging views retains exclusive session ownership and appends no task, receipt or permission. Existing approval/Stop/session-switch semantics remain unchanged.

## TDD / evidence

Vertical slices:

1. Shared held-context test first failed because `InspectContext` did not exist; implementation passed while retaining the session lock and byte-identical journal. Selected skill is a real fixture loaded through the production guidance adapter.
2. Empty production PTY fixture first failed with `Unknown local command ... /context`; registering the implemented inspection commands and shared queries passed empty context/trace/agents and Esc/no-inference/no-append assertions.
3. Shared recorded-tool paging first failed because `InspectTrace` did not exist. Production turn + bounded reference/detail queries passed, including UTF-8 paging, older cursor traversal and oversized-limit/missing-reference refusal.
4. Populated production PTY first failed with unknown `/trace REFERENCE`; additive argument dispatch and bounded secondary paging passed, including head/tail/previous-page and externally unchanged workspace/history. Context usage fixture reports known input 11, output 7, total 18 separately from estimates.
5. Recorded-child PTY first failed because child status was unavailable; the bounded shared child adapter passed exact identity and recorded-completed/nonactive status without resuming work.
6. Unknown-controller refinement first failed with missing `ControllerKnown`; the implementation now distinguishes unreadable evidence from a known nonactive controller. Shared real concurrent delegation proves two active child identities, one-row paging, unknown outcome while active, then recorded completion with released controllers; missing child evidence remains unknown.
7. Oversized-prefix fixture first failed because inspection accepted an oversized parent. Capped frozen-section reads now refuse with an explicit inspection-load-limit error.

Additional production PTY coverage executes verified macOS Code Mode, pages saved source/nested retained evidence/finish, returns to the previous page, and independently proves an untrusted OSC sequence never reaches the terminal and no query changes journal/workspace or invokes inference.

Passing targeted commands (not the full integration suite):

```sh
go test ./internal/app -run 'Test(HeldSession.*Inspection|ChildInspection|SessionInspectionAPI)' -count=1 -timeout=60s
go test ./cmd/thras -run 'TestTUI(Inspection|LocalCommands|Sessions)' -count=1 -timeout=90s
go test ./internal/infrastructure/session ./internal -count=1 -timeout=90s
go test -race ./internal/app -run 'Test(HeldSession.*Inspection|ChildInspection|SessionInspectionAPI)' -count=1 -timeout=60s
go test -race ./cmd/thras -run 'TestTUI(Inspection|LocalCommands|Sessions)' -count=1 -timeout=90s
```

Shell commands were executed through `rtk proxy`. The macOS race linker emits the existing `LC_DYSYMTAB` warning; tests pass without race reports. Architecture guard package passes, including presentation/inward dependency constraints. `git diff --check` passes.

No inference against a live provider, account/browser action, public/private eval execution, milestone/ATS change, release-build claim, or pilot authorization. Full combined regression and intended-build M9 acceptance remain later integration work.
