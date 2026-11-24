# 08: Complete the Node workspace cases

**What to build:** Make all three Node ecosystem cases runnable on pinned npm or pnpm tooling with independent verification of workspace and module behavior. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete NODE-01–03, reusing calibrated smoke fixtures. Pin relevant dependency state, lockfiles, Node and package-manager versions; include a real npm or pnpm monorepo task in the benchmark.
- [ ] Confirm each independent oracle rejects the starting state and passes a reference outcome. Measure relevant workspace linkage, targeted check evidence, or module compatibility without endorsing unrelated installs or file changes.
- [ ] Demonstrate the slice through the offline runner with the declared workspace profiles, without sharing hidden grading outputs with the agent (M8-AC-01, M8-AC-03).
