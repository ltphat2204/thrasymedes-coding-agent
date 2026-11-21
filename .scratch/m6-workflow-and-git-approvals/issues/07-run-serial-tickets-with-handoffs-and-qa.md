# 07: Run serial tickets with handoffs and QA

**What to build:** In a plain directory, run a multi-ticket task in dependency order with fresh work-unit sessions, durable handoffs, and an explicit QA decision.

**Blocked by:** [03: Pause and resume at alignment](03-pause-and-resume-at-alignment.md), [05: Review pinned changes in a fresh session](05-review-pinned-changes-in-a-fresh-session.md).

**Status:** ready-for-agent

- [ ] Tickets have stable identities, declared dependencies, and acceptance criteria. The CLI starts one ready ticket at a time and does not dispatch a blocked ticket. The fixture includes a dependency between two tickets.
- [ ] Implementation and review use separate fresh sessions. The next work unit receives recorded decisions, relevant references, and verification evidence through a handoff, not prior transcripts or approvals.
- [ ] Noninteractive QA stops with a resumable human gate. A rejection leaves work for correction instead of silently marking it accepted. No Git gate is required for this plain-directory path.
- [ ] This slice does not enable Git-backed multi-ticket writers without the commit boundary delivered in ticket 08.

**Source:** [M6 spec](../spec.md) · M6-AC-02, M6-AC-03
