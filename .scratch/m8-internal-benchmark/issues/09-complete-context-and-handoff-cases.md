# 09: Complete the context and handoff cases

**What to build:** Make the three context cases runnable with verifiable evidence of bounded output, continuation, and handoff. See the [M8 spec](../spec.md).

**Blocked by:** 03 — Prepare the six-case development smoke suite.

**Status:** ready-for-agent

- [ ] Complete CTX-01–03, including a distinct live-ready CTX-02 fixture with a prescribed stop and reopen. Keep the scripted BUG-04 crash/replay test in reliability evidence only.
- [ ] Freeze the expected task or handoff outcome and required trace evidence. Independently verify reference outcomes and reject the starting state, missing evidence, or replay of completed actions where applicable.
- [ ] Demonstrate the case lifecycle offline through the runner before live signoff. A task attempt may span turns or sessions without becoming multiple scored attempts (M8-AC-01, M8-AC-03).
