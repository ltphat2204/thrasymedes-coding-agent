# 05: Complete the bug-fix cases

**What to build:** Make all six small bug-fix cases runnable and independently scored on realistic TypeScript or JavaScript fixtures. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete BUG-01–06, reusing calibrated smoke fixtures. Pin each starting state and declare the task, allowed changes, toolchain, and required evidence.
- [ ] Show each oracle rejects the broken starting state and passes a reference fix. Verify the affected behavior and relevant regressions without relying on the agent's claimed test result.
- [ ] Demonstrate the slice through the offline runner. Keep graders and reference fixes separate and any private holdout assignment undisclosed (M8-AC-01, M8-AC-03).
