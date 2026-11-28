# 11: Preflight the intended macOS build offline

**What to build:** Produce a pinned macOS build and a readiness record for internal TUI acceptance. Rehearse the required scenarios through the production entrypoints, using deterministic providers and isolated workspaces, before asking for a live attempt.

**Blocked by:** 03 — Stop an active turn; 05 — Shared session auto-write; 07 — Provider route; 08 — Login/logout; 09 — Inspection views; 10 — Workflow and commit gates.

**Status:** ready-for-agent

- [ ] Pin executable identity, revision, platform and intended operator/provider profile; check ordinary CLI/JSONL regression and terminal restoration on that candidate, with no live inference.
- [ ] Capture artifact-bound M9-AC-02 evidence for exact approvals and denials, real Stop with process/lease release, unknown/no-replay recovery, and CLI/TUI auto-write parity. Confirm actual workspace effects and Git HEAD/index where applicable.
- [ ] Rehearse the public BUG-04 v1 candidate and calibrate its independent oracle outside the agent workspace; record the starting revision, scope, profile, evidence locations, and planned live operator steps.
- [ ] Publish a `ready` or `blocked` preflight. A passing offline rehearsal is not M9-AC-01, does not authorize live execution, and does not open the pilot.
