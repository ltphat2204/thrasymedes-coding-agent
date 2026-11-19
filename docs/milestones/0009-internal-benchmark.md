# M8 — Level 1 internal pre-pilot benchmark and core stabilization

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization)

## Scope

- Validate macOS isolation backends, provider recovery, nested-tool authorization, LSP process handling, worktree/undo conflict behavior, approval persistence, memory and child session recovery.
- Compare sequential core with/without lightweight delegation on equivalent code tasks and budgets; evaluate accepted changes, interventions, cost, test success, bugs and time.

## Acceptance criteria

- pass the explicit Level 1 benchmark + hard safety invariants in §21.6, with traces and comparable baseline; this is permission to invite a few testers, *not* a production release.
