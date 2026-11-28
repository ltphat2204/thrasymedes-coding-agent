# M9-06 — Local commands and bounded saved-session selection

Scope: [issue 06](issues/06-discover-commands-and-browse-sessions.md), [working spec](spec.md). Offline implementation evidence only; not M9 internal acceptance, release-binary preflight, account authorization or pilot signoff. Work is isolated to `/tmp/thras-m9-06`, branch `m9/06-commands`.

## Navigation and approved seams

Read inherited/root AGENTS, tracker conventions, TDD skill/tests/mocking, glossary, ADR 0023, working spec, issue 06, and `/tmp/thras-m9-exploration.md`. Queried the existing main-worktree Graphify graph first for session/open/log relationships; its pre-refactor paths were verified against current use-case/session, infrastructure/session, composition adapter, and production TUI sources. No graph regeneration or original-worktree modification.

User-approved seams:

1. Production `thras tui` dispatch through a controlling PTY, using the existing deterministic transport in the test subprocess. Observe real terminal rendering/keys, workspace bytes, core controller ownership, and gate/history evidence. This is not a separately pinned release binary.
2. Shared `usecase/session.ListSavedSessions` with real session storage adapters. Check bounded summaries, metadata, cancellation, unsafe entries and unchanged held-session bytes; do not assert presentation reducer internals.

## Red → green slices

- Local command PTY first failed because `/help` produced `Unknown local command`; implemented the local registry and secondary-view seam, then passed help/Esc/unknown/ordinary-prompt behavior. Exactly one request is permitted: the ordinary prompt. `/help` and unknown slash text never enter model history.
- Shared query first failed to compile because `ListSavedSessions` did not exist; added the inward summary/page API, optional read port and concrete bounded-header reader. A held newest session can be read without taking its lease, non-latest summaries retain saved workspace/model/provider, and the two-result query reports truncation.
- Selection PTY first failed because `/sessions` was not registered; implemented the bounded browser and idle-only ownership handoff. The chosen non-latest session is in a different saved workspace and has an older pinned model plus a pending alignment gate. Reopening generates zero provider requests, changes no gate/history bytes, releases the original controller, exclusively owns the selected session, and releases it on terminal exit.
- Cross-05 grant-clear tracer first failed before integration because `--auto-write` is not yet implemented on this branch. Per the parallel-delivery coordinator's instruction, the dependent test is **not** left failing in the Go suite: [the apply-ready integration patch](evidence/06-auto-write-switch.patch) retains it for the merger. It starts a fresh opted-in TUI, selects an older saved session, requires per-edit review, denies the edit, and independently checks unchanged bytes. The patch also adds `screen.SetMode(candidate.EditMode())` once 05 introduces those APIs. The resume Config already excludes invocation grants by construction. The combined 05/06 tracer is not claimed as passed here.

## Behavior and boundaries

- `/help` lists **only implemented** `/help` and `/sessions`. Unknown slash commands remain local errors. No placeholders claim provider/auth/context/trace/agents/workflow functionality.
- `Esc` returns from either secondary screen without starting a turn, changing a gate, or granting authority. Help remains usable during a turn; `/sessions` is idle-only and is rechecked at selection delivery.
- Query limits: caller chooses 1–50 summaries; TUI requests 20. Reader processes at most 256 candidate directory entries plus one name sentinel to detect truncation, reads only each candidate's first record with a 64 KiB ceiling, and sorts accepted summaries by creation time. Returned metadata has explicit per-field bounds. It never reads full journal history, prepares inference, or acquires a controller lock. Invalid IDs, unsafe/private-file/alias violations, malformed or oversized headers, delegated children, pinned reviews and workflow-owned/controller sessions are omitted.
- This is a bounded scan, **not** an exhaustive archive or a globally newest-session guarantee. The UI explicitly labels truncation and points known-ID users to `thras tui --resume ID`. Full history validation, workspace identity, pinned route/account/credential/check checks and exclusive ownership are enforced again by shared `Open` on selection.
- Switching constructs a fresh resume Config explicitly; it does not copy invocation grants or fresh-route overrides. The target is validated/acquired before the old idle session closes. Busy or incompatible target refusal keeps the original controller intact. Exit closes the currently selected session after worker join, not merely the original startup pointer.
- Presentation consumes typed read summaries only. No journal decoding, journal-path construction, second agent loop, workflow continuation or presentation permission policy.
- Reusable narrow seams for 07–10: `localCommand` registry/`dispatchLocal`, `localView`/`textView`/`showView`, and serialized controller handlers. Add real implementations to the registry when available; do not advertise unsupported commands.

## Verification before the 05 integration merge

- `go test ./cmd/thras -run '^TestTUI(LocalCommands|Sessions)' -count=1 -timeout=45s` — pass (help/unknown/Esc, non-latest pinned selection, busy-target preservation, active-turn refusal and Stop).
- `go test ./internal/app -run '^TestSavedSessionQuery' -count=1 -timeout=30s` — pass (bounded read-only selection, private/alias/unsupported/oversized header filtering, credential-fingerprint exclusion, scan cap, cancellation).
- `go test ./internal -run 'Test.*(Boundar|Guard)' -count=1 -timeout=60s` — pass.
- `go test -race ./cmd/thras ./internal/app -run '^Test(TUI(LocalCommands|Sessions)|SavedSessionQuery)' -count=1 -timeout=90s` — pass (cmd 25.195s, app 1.985s); macOS linker emits existing LC_DYSYMTAB warnings, no race reports.
- `go test ./cmd/thras -run '^TestTUI(LocalCommands|Sessions)' -count=10 -timeout=60s` — pass (9.815s).
- Initial `go test ./... -count=1 -timeout=180s` hit the aggregate cmd/thras deadline while `TestManagedWorktreeChatAndUnsupportedSources` had just started (reported 0s). Other packages passed. No lingering 06 process remained. Rerun with a sufficient explicit package deadline: `go test ./cmd/thras -count=1 -timeout=360s` — pass (168.041s). Do not misreport the first attempt as a clean full-suite run.

## Final branch verification and handoff

- `go test ./... -count=1 -timeout=360s` — **pass**, including cmd/thras (174.873s), app (8.017s), boundaries, storage/runtime, broker, public deterministic eval test packages and toolkit PTYs. This is the clean full-suite result after resolving the too-short aggregate deadline above.
- `git apply --check .scratch/m9-full-screen-tui/evidence/06-auto-write-switch.patch` — pass. This validates patch applicability only, not the deferred 05-dependent behavior.
- Latest integration at verification: `7c4ffe1` (`integration/m9-full-screen-tui`), already the branch base. Final merge/check and race result are recorded in the issue/report.
- After merging 05 and 06, apply the linked patch and run `go test ./cmd/thras -run '^TestTUISessionSwitchDropsFreshInvocationAutoWriteGrant$' -count=1 -timeout=45s`, then its race/repeated gate. Until then do not claim combined auto-write/session-browser evidence.

No shared ATS or milestone acceptance status changed; issue 06 evidence is offline only. No live inference, real account actions or private evaluation runs were performed.

## Integration follow-up

The deferred patch is now applied after the separate 05/06 `--no-ff` merges. [Combined integration evidence](05-06-integration-evidence.md) records mode/grant reset on selection, return to the original opted-in session and explicit reopen; focused combined production tests, core race, ten grant-drop race repetitions and boundaries pass. The static duplicate mode fragment was removed in favor of `SetMode(candidate.EditMode())`. Historical standalone results above remain unchanged. No combined full-suite or live M9 acceptance is claimed.
