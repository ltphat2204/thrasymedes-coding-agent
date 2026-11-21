# 03: Save and start from a handoff

**What to build:** After completing a work unit, the developer can save and inspect a handoff and use it to start a fresh session in the same workspace on the source model route.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] After a completed turn, `thras handoff save` takes developer-authored decisions and next work and optionally selected recorded check receipts. Validate evidence against the source session and store the handoff as an immutable journal entry. Do not infer completion from the model's reply.
- [ ] `thras handoff show HANDOFF_ID` inspects the record locally without a provider call. Distinguish a recorded check outcome, a check start with an unknown outcome, and no recorded check. Report verification as historical even if the files have changed.
- [ ] `thras run --handoff HANDOFF_ID` creates a different session ID in the same workspace and on the exact source route, even if the default changed. An incompatible workspace or route is refused before inference.
- [ ] A scripted CLI test confirms only the handoff is imported, not the conversation or approvals. A new edit or check still needs fresh approval.

[Parent spec](../spec.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · **Covers:** M3-AC-04.
