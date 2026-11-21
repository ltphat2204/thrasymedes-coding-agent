# 01: Discover Node workspaces

**What to build:** Let the developer inspect the selected checkout's Node project and workspace structure with `thras project`, without executing the project or changing tool permissions.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] Discover npm and pnpm workspace members, root and member package metadata, TypeScript configs, and script names. Recognize npm, pnpm, Yarn and Bun lockfiles without promising Yarn or Bun workspace traversal.
- [x] Keep discovery scoped to the selected checkout, with bounded reads and results. Discovery is local: it makes no provider call, writes no project data, and launches no package manager, script, or installer.
- [x] Keep the existing pinned root npm checks and explicitly configured manual checks under their existing approval and stale-definition rules. A discovered member script is not a runnable check.
- [x] Exercise the CLI on npm and pnpm layouts and a plain directory, and verify that inspecting the project leaves files unchanged and runs no project code.

[Parent spec](../spec.md) · **Covers:** Node discovery in M4-AC-04.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-04; evidence committed in `20de15e`.
