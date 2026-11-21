# 04: Compact a long turn and resume from its checkpoint

**What to build:** In one long CLI turn, Thrasymedes makes room by compacting older, resolved exchanges. The next provider request uses the compacted view, and reopening the session restores that view without replaying actions.

**Blocked by:** [01 — Enforce and explain context budgets](01-enforce-and-explain-context-budgets.md) and [02 — Retrieve retained evidence by reference](02-retrieve-retained-evidence-by-reference.md).

**Status:** ready-for-agent

- [ ] A scripted CLI turn crosses the configurable soft trigger (75% by default) between model requests. At a compaction boundary, select only eligible, completed exchanges. Keep every recorded user message verbatim and in order, keep the latest two completed assistant exchanges intact, and never split a tool-call group. Roll up an earlier summary only with newly eligible history.
- [ ] The pinned provider receives a bounded, tool-free summarization request. Preflight it without recursion. Validate the structured response and its references locally; use recorded events for changes and verification rather than model claims. The resulting summary is historical context, not system policy, and references retained outcomes the model can look up.
- [ ] Accept a replacement only if it fits the hard limit and either crosses down to the soft trigger or shrinks estimated input by at least 10%. If the attempt does not produce a valid improvement but the original request fits, continue with the original view. Otherwise use the exhaustion receipt without dropping protected input.
- [ ] Record the attempt before inference and activate the validated summary and coverage in one durable journal record. Keep the original journal and traces; local context inspection shows the compaction checkpoint. Verify request formatting in supported provider dialects, including ChatGPT plan, without orphaned calls or stale continuation data.
- [ ] Reopen via the CLI and verify the model gets the restored view only after a fresh instruction. An earlier action or approval is not replayed. This ticket demonstrates the single-attempt path; the next ticket adds the distinct second attempt and manual entry point.

[Parent spec](../spec.md) · [ADR-0010](../../../docs/adr/0010-journal-compaction-attempts-and-checkpoints.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · **Covers:** progress behavior in M3-AC-01, checkpoint and projection behavior in M3-AC-02, and stable references in M3-AC-03.
