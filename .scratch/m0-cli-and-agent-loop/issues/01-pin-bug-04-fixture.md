# 01: Pin the BUG-04 fixture and independent verifier

**What to build:** A developer can reproduce the BUG-04 pagination defect in a trusted disposable workspace, run the failing project check, and independently verify a candidate fix.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] A fresh copy of the pinned JavaScript baseline reproduces BUG-04 with `node --test` and requires no package installation.
- [ ] The attempt can record the starting revision, fixture version, and Node version. Resetting the fixture does not modify the original or a developer's workspace.
- [ ] The independent verifier runs outside the agent workspace, rejects the baseline, and accepts a corrected copy. It checks pagination boundaries, duplicate items, and patch scope. The agent workspace contains neither the verifier nor the reference fix.
- [ ] Document how to reproduce the baseline and verify a candidate without using a provider or invoking `thras`.

[Parent spec](../spec.md) · Supports M0-AC-01 and M0-AC-03.
