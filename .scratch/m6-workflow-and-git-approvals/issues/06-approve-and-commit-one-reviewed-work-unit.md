# 06: Approve and commit one reviewed work unit

**What to build:** Create one explicit, resumable commit proposal for a reviewed task or ticket. Publish only that work unit's approved changes, even in a dirty checkout.

**Blocked by:** [03: Pause and resume at alignment](03-pause-and-resume-at-alignment.md), [05: Review pinned changes in a fresh session](05-review-pinned-changes-in-a-fresh-session.md).

**Status:** ready-for-agent

- [ ] In a Git checkout, the proposal binds a single work unit's review, attributable patch, candidate tree, checkout, base commit, branch, index state, message, evidence, and expiry. A plain directory cannot create a proposal, and creating or inspecting a proposal never stages changes or commits.
- [ ] Separate explicit approval of the shown fingerprint commits only that work unit, preserving unrelated staged, unstaged, and untracked work. Approval cannot authorize any remote action.
- [ ] Refuse overlapping user edits, ambiguous or unknown attribution, and drift in the reviewed patch, tree, checkout, base, branch, or index before mutation.
- [ ] Present historical checkout checks distinctly from exact-candidate-tree verification, and say when no check ran. Approval cannot turn historical evidence into a pass for the candidate tree.
- [ ] A noninteractive pending Git gate is inspectable after restart. If an interruption leaves a recorded action start without a known result, report an unknown outcome and never replay the commit.

**Source:** [M6 spec](../spec.md) · M6-AC-03, M6-AC-04
