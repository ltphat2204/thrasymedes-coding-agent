# 07: Complete the refactor cases

**What to build:** Make all four multi-file change cases runnable and independently verify that each change meets the request without breaking unrelated behavior or contracts. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete REF-01–04, reusing calibrated smoke fixtures. Pin each initial state and declare the requested change, allowed scope, and required evidence.
- [ ] Demonstrate independent oracle rejection of the starting state and acceptance of a reference change. Include relevant preserved behavior, compatibility, or versioned configuration alongside the newly requested outcome.
- [ ] Demonstrate the slice through the offline runner without exposing private graders or holdout assignment (M8-AC-01, M8-AC-03).
