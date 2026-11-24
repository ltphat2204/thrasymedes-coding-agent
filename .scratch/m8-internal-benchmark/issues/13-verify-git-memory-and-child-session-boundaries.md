# 13: Verify Git, memory, and child session boundaries

**What to build:** Make the remaining reliability checks reproducible for approval persistence, project memory, and child session recovery on the existing CLI. See the [M8 spec](../spec.md).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map SYS-GIT-01–03, SYS-SUB-01–02, and M8-MEM-01 to named tests, prerequisites, observed assertions, and trace references. Reuse existing tests and add only missing coverage.
- [ ] Verify protection from task start, stale and noninteractive approvals, memory scope and freshness, and that recalled text cannot grant approval. Verify a child cannot exceed its authorized scope and competing writers do not mutate concurrently.
- [ ] Run the real child deadline and interruption checks. Independently verify preserved edits, released leases, and no side-effect replay, and record any skip or missing evidence as a gap (M8-AC-02).
