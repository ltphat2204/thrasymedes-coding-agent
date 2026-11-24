# 11: Verify provider and session recovery

**What to build:** Make the provider and context parts of the reliability gate reproducible with named tests, independent assertions, and inspectable traces. See the [M8 spec](../spec.md).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map SYS-PROV-01–04 and SYS-CTX-01–03 to named tests, setup, observable assertions, and evidence references. Reuse existing scripted-provider and crash/replay tests where they prove the requirement; fill only demonstrated gaps.
- [ ] Verify bounded recorded cooldown without automatic retry or route switch, no duplicated effects after stream interruption, isolated accounts and usage provenance, valid compaction boundaries, and persistence without replay after interruption.
- [ ] Capture a reproducible run on the tested revision. Distinguish trace gaps or skips from passes and provide the exact prerequisites for a fresh final-build run. Keep scripted runs out of the live coding score (M8-AC-02).
