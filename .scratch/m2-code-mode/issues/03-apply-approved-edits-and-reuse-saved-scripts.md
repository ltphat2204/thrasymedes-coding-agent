# 03: Apply approved edits and safely reuse saved scripts

**What to build:** A saved Code Mode script can propose edits to existing workspace files. The developer reviews each edit individually and can see what remains if the script stops partway through. Reopening a session never reruns the script; explicit reuse is a fresh run requiring fresh approvals.

**Blocked by:** [01 — Run and inspect a read-only Code Mode script](01-run-and-inspect-a-read-only-code-mode-script.md).

**Status:** ready-for-agent

- [ ] The Tool Broker validates each nested edit under the same workspace and precondition checks as a direct edit. Only the reviewed edit can take effect after fresh approval; denial, unavailable input, or a deadline while awaiting approval leaves that edit unapplied.
- [ ] A script that fails or is interrupted after an approved edit leaves the completed change in place. A trace distinguishes completed and denied actions from a recorded start without a result. Neither the receipt nor resume claims a rollback occurred.
- [ ] Resume never replays scripts or nested calls. An explicit request can reuse saved source only in its owning session, produces a new run and trace, and does not carry forward any approvals. Other-session references are refused.
- [ ] Deterministic CLI tests exercise a successful nested edit, denial and expired approval, a partial failure with the completed edit still present, and reuse versus resume without replay.

[Parent spec](../spec.md) · [M2 acceptance criteria](../../../docs/milestones/0003-code-mode.md#acceptance-criteria) · **Covers:** the edit and reuse portions of M2-AC-01/03.
