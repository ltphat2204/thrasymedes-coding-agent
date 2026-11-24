# 24: Complete Git, delegation, and memory reliability evidence

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Retain inspectable final-build evidence for Git approvals, delegation boundaries and replay, and memory.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map the three `SYS-GIT-*`, two `SYS-SUB-*`, and `M8-MEM-01` cases to named assertions, macOS setup, revisions, executable digests, and trace references.
- [ ] Cover startup Git restrictions, stale and overlapping approvals, durable approval and replay behavior, child scope and writer leases, the real 45-second child deadline, and memory lifecycle and authority boundaries.
- [ ] Preserve independent evidence of effects and no replay through interruption. Label crash-test variants separately from the pinned production binary; do not count named-test logs as product traces.
- [ ] Retain owner-only evidence and record failed or missing assertions as blockers. Do not use live inference or private qualification inputs.
