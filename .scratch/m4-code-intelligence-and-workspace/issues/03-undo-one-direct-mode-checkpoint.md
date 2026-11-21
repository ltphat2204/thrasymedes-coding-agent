# 03: Undo one direct-mode checkpoint

**What to build:** Let the developer explicitly restore one agent edit in direct mode, without resetting Git, merging over their changes, or rolling back unrelated files.

**Blocked by:** [02 — Review agent-only changes](02-review-agent-only-changes.md).

**Status:** resolved

- [x] `thras undo --checkpoint ID` selects the newest unreverted checkpoint for its path in the owning session and checkout. If the current file still matches the recorded post-edit state, restore the exact previous bytes and mode and leave the index and unrelated files untouched.
- [x] Reuse the workspace mutation lock and revalidate path, identity, content and mode immediately before restoration. Refuse older, foreign, stale, unsafe, missing, replaced or unresolved targets without writing. Do not merge or run a destructive Git operation.
- [x] Record restore intent before the write and completion afterward. An interrupted restore remains unknown even if the intended bytes are present; show the affected path, refuse automatic recovery, and never replay the restore or invent a completion.
- [x] Exercise a successful restore, refusal after a same-file user edit, checkpoint ordering, and an interruption at the restore completion boundary through the real CLI. Check bytes, mode, unchanged index, and no replay after reopening.

[Parent spec](../spec.md) · **Covers:** conflict-aware restore and restore interruption in M4-AC-02.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-02; evidence committed in `20de15e`.
