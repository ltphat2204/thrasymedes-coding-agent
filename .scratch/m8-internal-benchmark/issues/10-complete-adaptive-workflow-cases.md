# 10: Complete the adaptive workflow cases

**What to build:** Make the three workflow cases runnable and verify when a direct change, clarification, or fresh review finding is the correct outcome. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete FLOW-01–03. Pin each case and declare its observable reference outcome, including when the correct result is not a patch.
- [ ] Calibrate independent oracles to reject missing or wrong outcomes and accept the expected minimal direct edit, clarification before mutation, or review finding bound to a pinned diff. The agent's self-report alone is not proof.
- [ ] Demonstrate the slice through the offline runner with existing workflow and human gate behavior unchanged (M8-AC-01, M8-AC-03).
