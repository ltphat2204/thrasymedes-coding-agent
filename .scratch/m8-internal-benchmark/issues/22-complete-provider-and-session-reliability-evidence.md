# 22: Complete provider and session reliability evidence

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Retain inspectable final-build evidence for the provider and context obligations, not only named-test pass events.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map evidence for all four `SYS-PROV-*` and three `SYS-CTX-*` cases to their named assertions, macOS setup, revisions, executable digests, trace digests, and applicable session/event references.
- [ ] Cover provider partial streams, interruption and cooldown, routing and usage/account boundaries, plus compaction and session replay. Distinguish the retained clean-restart trace from crash, concurrent-writer, and truncated-journal evidence.
- [ ] Use the pinned production CLI where the assertion can be exercised directly. Identify test-only transport, in-process, and crash-instrumented variants explicitly; do not count Go test logs as product traces.
- [ ] Retain owner-only evidence and record failed or missing assertions as blockers. Do not use live inference or private qualification inputs.
