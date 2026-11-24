# 02: Report attempt evidence separately from verification

**What to build:** A maintainer can see whether a turn ended, what was approved and applied, what the workspace actually contains, and whether the independent oracle passed. Extend the existing evaluator without changing the CLI completion or exit contract. See the [recovery spec](../spec.md) and [M8-AC-05](../../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization).

**Blocked by:** None (can start immediately). Deliver after 01 by preference, not dependency; existing CLI evidence is sufficient to verify this slice.

**Status:** ready-for-agent

- [ ] The maintainer report presents turn status, approval requests and decisions, applied edits and unknown edit outcomes, independently observed workspace state, and independent grading as separate observations. Missing evidence is unknown; a confirmed empty result is zero.
- [ ] Attribute agent-only changes from recorded outcomes, using the private session journal for nested Code Mode calls and reusing workspace checkpoint outcomes where available. Tests verify a nested edit is counted once, denied and no-op edits are not counted as applied, and a start without a durable result remains unknown even if the expected bytes are present.
- [ ] Exercise the existing evaluator offline: a completed no-edit repair with a rejecting oracle fails; an approved repair with a passing oracle passes; a legitimate no-change case can pass its declared oracle; a missing or invalid verdict cannot pass. The observed workspace and oracle verdict remain distinct from missing edit evidence.
- [ ] A redacted failure category and reference to private evidence make failures reviewable without publishing raw payloads, filenames from private evidence, credentials, reference fixes, or locked holdout details. Keep the existing evidence store and the original live attempt record intact.
- [ ] Run only offline checks. Do not start or replace a live slot or treat these checks as proof of live model repair quality or M8 signoff.
