# 04: Review a completed writer child's pinned changes

**What to build:** Get an independent fresh review of a delegated edit, tied to the evidence the reviewer actually saw. See the [M7 spec](../spec.md).

**Blocked by:** [03: Delegate one approved writer](03-delegate-one-approved-writer.md).

**Status:** ready-for-agent

- [ ] The parent can delegate M6 fresh review of a completed writer child from the same parent run. Refuse unrelated, unfinished, or ambiguously attributed changes. Manual `thras review run` remains available for other completed sessions.
- [ ] The fresh reviewer receives the pinned attributable patch, spec or ticket, project standards, available acceptance criteria, and verification evidence. It sees no implementation transcript, approval decisions, or live workspace inputs after pinning.
- [ ] A reviewer can run alongside an explorer within the read-only batch limits. Once inputs are pinned, changing the live checkout does not change the review inputs.
- [ ] Separate spec-compliance and code-quality findings are linked to the recorded input fingerprint. Historical checks and advisory findings are not presented as independent verification or human acceptance.
- [ ] A scripted CLI test inspects the reviewer request, verifies both findings and their fingerprint, and checks refusal of an invalid source or a request for workspace access (M7-AC-05).
