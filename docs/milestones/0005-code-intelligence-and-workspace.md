# M4 — macOS/Node coding intelligence and safe workspace

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace)

## Scope

- Node monorepo detection, `typescript-language-server` client (definition/references/symbols/diagnostics), Git status/diff, direct mode checkpoint journal, conflict-aware restore, managed worktree mode, CLI agent-only diff review.

## Acceptance criteria

- edits in a dirty repo do not erase user changes; direct rollback refuses unsafe overwrites; worktree branch is isolated; LSP follows references across TS packages.

See the [shared M0–M7 requirements](README.md).
