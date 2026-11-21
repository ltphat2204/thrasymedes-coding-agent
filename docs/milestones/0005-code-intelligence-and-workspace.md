# M4 — macOS/Node coding intelligence and safe workspace

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) · [SR-05](../spec/0001-go-coding-harness/srs.md#sr-05) · [ADR-0011](../adr/0011-attribute-workspace-changes-to-completed-edits.md)

## Scope

- Direct mode by default; explicit, session-bound managed Git worktrees. Local Git status and session-scoped agent-only diff; individually recoverable direct edits without changing the index.
- Read-only Node monorepo discovery and opt-in `typescript-language-server` for definitions, references, hover, document/workspace symbols, and diagnostics. No automatic dependency setup, new check-execution authority, automatic mode routing, or privileged Git review gates.

## Acceptance criteria

- **M4-AC-01:** Dirty-tree changes remain intact, and agent-only review excludes user changes, unowned changes, and unknown outcomes.
- **M4-AC-02:** Direct undo restores a matching current postimage to its recorded preimage and refuses conflicting or unresolved paths. Incomplete writes and restores are never replayed.
- **M4-AC-03:** A managed worktree starts from the current commit on a separate branch without local secrets, dependencies, or changes; it is retained and session-bound on resume.
- **M4-AC-04:** npm/pnpm discovery is read-only. The real opted-in TypeScript server returns cross-package navigation and diagnostics on the pinned TS-01 CLI fixture; an independent verifier checks the coding result.
- **M4-AC-05:** Record deterministic tests, fixture metrics, and a failure review. A new live model trial is not required.

See the [shared M0–M7 requirements](README.md) and [verified M4 exit-gate evidence](../../evals/ts-01/m4-evidence.md).
