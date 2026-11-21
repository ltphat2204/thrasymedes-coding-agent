# 02: Run two explorers under shared checkout leases

**What to build:** Run two independent explorers at the same time without either inspecting another Thrasymedes run's partially applied writes. See the [M7 spec](../spec.md).

**Blocked by:** [01: Run and inspect one read-only child](01-run-and-inspect-one-read-only-child.md).

**Status:** ready-for-agent

- [ ] An opted-in task runs a foreground batch of up to two explorers concurrently. A scripted provider barrier shows both active before either is released; each receives its own assignment and returns bounded evidence-linked results.
- [ ] Reject an oversized batch before dispatch and enforce four admitted child runs per opted-in task across its requests. A failed or cancelled admitted child still counts.
- [ ] Live explorers share a read lease by checkout identity. A competing Thrasymedes workspace mutation in another invocation waits until they release it; a live explorer likewise waits behind an active mutation. Lease wait counts toward the child deadline.
- [ ] Read-only work leaves files and Git metadata unchanged. The lease does not claim to block editors or other processes outside Thrasymedes.
- [ ] Status reports per-child usage and task totals without counting requests twice; a provider response with missing usage is visible as incomplete accounting, not zero (M7-AC-01, 03, 04).
