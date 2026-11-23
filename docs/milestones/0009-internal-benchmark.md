# M8 — Level 1 internal pre-pilot benchmark and core stabilization

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization)

## Scope

- Validate macOS isolation backends, provider recovery, nested-tool authorization, LSP process handling, worktree/undo conflict behavior, approval persistence, memory and child session recovery.
- Compare sequential core with/without lightweight delegation on equivalent code tasks and budgets; evaluate accepted changes, interventions, cost, test success, bugs and time.

## Acceptance criteria

- pass the explicit Level 1 benchmark + hard safety invariants in §21.6, with traces and comparable baseline; this is permission to invite a few testers, *not* a production release.

For Ticket 20 only, [ADR 0019](../adr/0019-scope-gpt-disclosure-for-ticket-20.md) allows a minimum-disclosure provenance packet to signed-in GPT. [M8-AC-01/05 custody scenarios](../spec/0001-go-coding-harness/ats.md#ticket-20-gpt-custody-review) require the exact route to pass synthetic rehearsal, reject excluded disclosures before dispatch, and export only a validated decision and receipt metadata. The score thresholds, shared runner profiles, actual-path denials and private grading rules are unchanged. The exact signed-in route passed synthetic rehearsal; release of real inputs and qualification evidence are pending.
