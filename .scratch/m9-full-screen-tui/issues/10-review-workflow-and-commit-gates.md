# 10: Review workflow status and resolve an exact commit gate

**What to build:** Open `/workflow` to inspect workflow decisions and ticket status, then inspect and explicitly resolve a pending commit gate using the same shared Git proposal validation as the CLI.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** resolved

## Comments

- Claimed in `/tmp/thras-m9-10`, branch `m9/10-workflow`. Agreed seams per task: production TUI dispatch through a deterministic PTY (rendered review/key decisions; independent disposable Git HEAD/index/work/journal assertions), plus shared held-session application APIs (same validation without reopening the journal). No live inference/account/private-eval work.

- [x] Show the workflow/profile explanation, ticket status, and pending gate for the selected work. Opening the view or resuming a session does not advance a gate.
- [x] Present the specific commit proposal for review before accepting a decision. A denial or stale, mismatched, expired, or cross-action decision does not mutate Git HEAD or index.
- [x] In a disposable Git fixture, the exact reviewed approval commits only attributable reviewed changes, preserves unrelated work, and advances only that gate. A prior edit approval does not count as a commit approval.
- [x] Push remains in the CLI behind its distinct reviewed proposal; the TUI view cannot authorize it implicitly.

## Answer

Recovered and completed the existing `/workflow [RUN_ID]` implementation without
writing to the original worktree. Bounded shared projections show profile,
tickets and human gates. The exact pending commit review reuses navigable,
request-bound approval UI; held-session/selected-implementation resolution shares
the CLI's Git validation and never continues the runner or resolves QA.

Production PTYs prove two-ticket active/waiting/QA status, inert inspection,
exact-only publication preserving unrelated work, denial, stale HEAD/index/files,
local-only reason input, no proposal/edit-consent escalation, CLI-only push and
no replay. Held application tests cover mismatched, cross-action, expired,
superseded and canceled responses. Recovery count-one workflow, race, related
Git/workflow regression, complete TUI slice and architecture checks pass.
Default targeted vet retains four diagnostics in unchanged files; restricted
`-composites=false` vet passes. The handoff's previous aggregate count-three
timeout is not a pass; original logs were not recovered.

[Evidence, exact commands, limitations and merger handoff](../10-workflow-evidence.md).
Ticket 08's parallel `accountAction` field is not in this base: merger must add
its exclusion to both workflow view/effect guards and verify the overlap with a
production-PTY regression. Full integration suite remains for the merger; no
live inference/account/private evaluation or M9 acceptance is claimed.

## Integration review follow-up

SPEC P2 exposed an input-bound gap in the earlier “bounded” projection claim:
workflow views reopened uncapped raw journals even for the held session. The
review fix reuses held evidence and frozen, 4 MiB-capped reads for other selected
runs/implementations, with explicit unavailable errors. STANDARDS P3 also removes
duplicated session presentation setup and its safety/identity-notice drift.
[Finding dispositions, red/green API and production-PTY regressions, focused race,
600s full-suite pass, boundaries and limits](../review-fixes-evidence.md).
Proposal mutation validation remains unchanged. This follow-up does not supply
independent review approval or live M9 acceptance; tickets 11/12 remain separate.
