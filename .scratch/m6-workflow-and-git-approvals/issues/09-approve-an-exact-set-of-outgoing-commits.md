# 09: Approve an exact set of outgoing commits

**What to build:** Let a developer separately approve an ordinary GitHub HTTPS branch push for an exact set of reviewed commits, without accidentally publishing other local history.

**Blocked by:** [06: Approve and commit one reviewed work unit](06-approve-and-commit-one-reviewed-work-unit.md).

**Status:** ready-for-agent

- [ ] A proposal shows the exact GitHub destination and branch and every outgoing commit. The controlled fixture can publish two separately approved commits through one non-force push.
- [ ] Refuse unrelated unreviewed outgoing commits, drift in the destination or outgoing set, unsupported transports, force pushes, and custom helpers.
- [ ] Creating or inspecting the proposal makes no remote write. A local commit approval cannot authorize a push. An unknown push outcome is reported without automatic retry, and push approval cannot initiate a PR.
- [ ] Verify the proposal and the effects or refusal using a controlled remote fixture; no real push is required.

**Source:** [M6 spec](../spec.md) · M6-AC-03, M6-AC-06
