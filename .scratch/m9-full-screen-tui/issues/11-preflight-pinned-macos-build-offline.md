# 11: Preflight the intended macOS build offline

**What to build:** Produce a pinned macOS build and a readiness record for internal TUI acceptance. Rehearse the required scenarios through the production entrypoints, using deterministic providers and isolated workspaces, before asking for a live attempt.

**Blocked by:** 03 — Stop an active turn; 05 — Shared session auto-write; 07 — Provider route; 08 — Login/logout; 09 — Inspection views; 10 — Workflow and commit gates.

**Status:** resolved
**Resolution:** WAIVER — maintainer-requested administrative closure for `v0.1.0-alpha.1`; live-profile/isolation confirmation deferred, not satisfied.

## Original validation checklist (unchecked work is deferred, not passed)

- [ ] Pin executable identity, revision, platform and intended operator/provider profile; check ordinary CLI/JSONL regression and terminal restoration on that candidate, with no live inference.
- [x] Capture artifact-bound M9-AC-02 evidence for exact approvals and denials, real Stop with process/lease release, unknown/no-replay recovery, and CLI/TUI auto-write parity. Confirm actual workspace effects and Git HEAD/index where applicable.
- [x] Rehearse the public BUG-04 v1 candidate and calibrate its independent oracle outside the agent workspace; record the starting revision, scope, profile, evidence locations, and planned live operator steps.
- [x] Publish a `ready` or `blocked` preflight. A passing offline rehearsal is not M9-AC-01, does not authorize live execution, and does not open the pilot.

## Historical blocked preflight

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

## Answer

Resolved administratively by a **maintainer-requested WAIVER / deferred live gate**, not by completion of the missing profile/isolation confirmation. The user explicitly requested closing the remaining tickets, delivery to main, a tool-focused README and a release. That delivery decision permits closing this tracking item as an alpha release exception only; it does not make the historical preflight `ready`, authorize inference or satisfy acceptance criteria.

The retained executable, manifest, passing offline checks and historical blocked record above are preserved. M9 live acceptance is **not demonstrated**; M9-AC-01 and M9-AC-02 remain unpassed/pending validation. A future live attempt must revalidate the intended release executable and trust profile, confirm isolation, and obtain separate bounded live authorization. No automatic pilot invitation or live run follows.

Current disposition: [milestone](../../../docs/milestones/0011-full-screen-tui.md), [ATS](../../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui), [handoff](../12-acceptance-handoff.md).

## Comments

- **Maintainer delivery decision (this change):** close remaining tickets and prepare the alpha release. Applied as a waiver/deferment, not a test pass; original blocked evidence and unchecked requirements remain historical validation debt. No architecture or permission change is made.
