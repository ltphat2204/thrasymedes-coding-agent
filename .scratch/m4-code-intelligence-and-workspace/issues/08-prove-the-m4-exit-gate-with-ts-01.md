# 08: Prove the M4 exit gate with TS-01

**What to build:** Prove the integrated M4 behavior on macOS. Demonstrate a cross-package rename using the actual language server and CLI, then record independent fixture verification and deterministic workspace safety evidence.

**Blocked by:** [01 — Discover Node workspaces](01-discover-node-workspaces.md), [03 — Undo one direct-mode checkpoint](03-undo-one-direct-mode-checkpoint.md), [04 — Start and resume a managed worktree](04-start-and-resume-a-managed-worktree.md), [06 — Inspect hover and symbols](06-inspect-hover-and-symbols.md), and [07 — Report current TypeScript diagnostics](07-report-current-typescript-diagnostics.md).

**Status:** resolved

- [x] Turn the catalog's TS-01 design into a reproducible pnpm fixture with a pinned baseline, exact toolchain versions, and an independent verifier outside the agent workspace. Provision the toolchain explicitly outside Thrasymedes; the CLI installs nothing.
- [x] Use a scripted provider with the real CLI and installed `typescript-language-server`. Observe real cross-package definitions, references and diagnostics; use the returned references to drive individually approved rename edits. A skip, mock language server, or precomputed reference result does not pass this gate.
- [x] Run the independent verifier: declaration and call-site edits are correct, the project typecheck passes, and an unrelated same-spelled string remains unchanged.
- [x] Run the integrated deterministic suite. Verify dirty-tree attribution, restore and interruption safety, verified worktree selection, and the discovery and LSP trust boundaries. Record the revision, fixture and toolchain metadata, elapsed time, tool outcomes, changed paths, verifier result, and a failure review mapped to M4-AC-01–05. Leave any unproven criterion open. No new live-model trial is required.

[Parent spec](../spec.md) · [M4 acceptance criteria](../../../docs/spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) · [TS-01 catalog](../../../evals/case-catalog.yaml) · **Covers:** the integrated gate, real fixture in M4-AC-04, and evidence in M4-AC-05.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-01–05; evidence committed in `20de15e`.
