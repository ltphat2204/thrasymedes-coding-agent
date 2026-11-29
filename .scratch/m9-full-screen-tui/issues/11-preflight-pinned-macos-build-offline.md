# 11: Preflight the intended macOS build offline

**What to build:** Produce a pinned macOS build and a readiness record for internal TUI acceptance. Rehearse the required scenarios through the production entrypoints, using deterministic providers and isolated workspaces, before asking for a live attempt.

**Blocked by:** 03 — Stop an active turn; 05 — Shared session auto-write; 07 — Provider route; 08 — Login/logout; 09 — Inspection views; 10 — Workflow and commit gates.

**Status:** ready-for-human

- [ ] Pin executable identity, revision, platform and intended operator/provider profile; check ordinary CLI/JSONL regression and terminal restoration on that candidate, with no live inference.
- [x] Capture artifact-bound M9-AC-02 evidence for exact approvals and denials, real Stop with process/lease release, unknown/no-replay recovery, and CLI/TUI auto-write parity. Confirm actual workspace effects and Git HEAD/index where applicable.
- [x] Rehearse the public BUG-04 v1 candidate and calibrate its independent oracle outside the agent workspace; record the starting revision, scope, profile, evidence locations, and planned live operator steps.
- [x] Publish a `ready` or `blocked` preflight. A passing offline rehearsal is not M9-AC-01, does not authorize live execution, and does not open the pilot.

## Comments

Offline implementation and artifact checks completed on the retained production
executable, SHA-256 `6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269`.
[Readiness/evidence and precise human handoff](../11-preflight-evidence.md) ·
[Artifact manifest](../evidence/11-artifact-manifest.json).

**Blocked, not resolved:** executable/revision/platform are pinned, CLI/JSONL and
PTY restoration checked, but the intended live operator/provider/model/limits
and isolated runner/evaluator profile have not been confirmed. The first
checkbox remains open for that reason. Human confirmation cannot be inferred
from the fake-provider rehearsal or historical authorizations. No live account
action, inference, private evaluation or pilot was performed/authorized;
M9-AC-01/02 remain pending and ticket 12 requires its own authorization.
