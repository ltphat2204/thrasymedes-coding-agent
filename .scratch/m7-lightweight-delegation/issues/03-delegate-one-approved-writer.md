# 03: Delegate one approved writer

**What to build:** Delegate approved changes to explicitly named files while one child owns the workspace writer lease. Inspect the changes under that child's session, not the parent's. See the [M7 spec](../spec.md).

**Blocked by:** [02: Run two explorers under shared checkout leases](02-run-explorers-under-shared-checkout-leases.md).

**Status:** ready-for-agent

- [ ] An opted-in parent waits for a single foreground writer in the same checkout. Reject mixed reader/writer requests and multiple writers in one batch without dispatching them.
- [ ] Hold the cross-process writer lease for the full child run, including between edits. Independently launched Thrasymedes edits, project checks, undo, and other workspace mutations honor it. Demonstrate waiting in both directions with live explorers and verify checkout aliases do not create separate leases.
- [ ] Each edit is labeled as the child's action and individually approved. Denials and unattended requests do not write. Refuse edits to unnamed or invalid paths and to workflow-sensitive files; those sensitive edits still use the parent's existing safety gate. Retain stale-edit checks and the Git boundary.
- [ ] Approved changes and checkpoints belong only to the child; the parent links to them without including them in its diff. Existing review and Git proposal commands can use the owning child, and a commit still needs separate M6 approval.
- [ ] Scripted CLI tests verify a successful in-scope edit, refusals with no side effects, exclusivity between edits, and attributable changes (M7-AC-02, 03).
