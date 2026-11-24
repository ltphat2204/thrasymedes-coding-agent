# 06: Complete the TypeScript cases

**What to build:** Make all five TypeScript cases runnable with verifiable outcomes for cross-package symbols, types, and references. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete TS-01–05, reusing calibrated smoke fixtures. Pin the TypeScript and relevant LSP/toolchain versions and declare workspace profiles. Use a plain-directory copy only where model-requested LSP or project checks are needed.
- [ ] Confirm each independent oracle rejects its starting state and accepts a scoped reference change. Verify relevant behavior and types across packages instead of treating a model's claimed diagnostic as evidence.
- [ ] Demonstrate the slice through the offline runner and keep private grading materials and holdout assignment beyond the agent (M8-AC-01, M8-AC-03).
