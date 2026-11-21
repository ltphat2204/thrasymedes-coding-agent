# 04: Start and resume a managed worktree

**What to build:** Give a developer an explicit separate checkout for a task, while leaving their current branch, index, and files untouched. Retain the managed worktree for later review and resume.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] New `run` and `chat` invocations can select `--workspace worktree`. Require a conventional Git checkout with a valid current commit and start a separate task branch at that commit. Direct stays the default and still works in a plain directory.
- [x] Materialize only committed contents. Preserve the source branch, index and files; do not copy local staged, unstaged, untracked or ignored content, or run checkout hooks, external filters, submodule initialization, or dependency setup.
- [x] Report the worktree path and retain it on exit. Bind the session to the verified managed checkout, never switch modes on resume, and refuse a moved, missing, replaced or unverified checkout without recreating it or falling back.
- [x] Keep Git metadata excluded from file tools and reject unmanaged linked checkouts. Use the verified selected checkout for session-scoped local operations rather than silently using the source checkout.
- [x] Test from a real dirty Git checkout: verify the starting commit, isolated branch, unchanged source and index, absent local secrets and dependencies, no hook or filter execution, and successful resume only from the original managed checkout.

[Parent spec](../spec.md) · **Covers:** M4-AC-03.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-03; evidence committed in `20de15e`.
