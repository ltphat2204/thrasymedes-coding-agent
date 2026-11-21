# 08: Require a ticket commit before the next writer

**What to build:** Run serial tickets in a Git-backed workflow without letting another ticket overwrite the earlier ticket's reviewed edits before its own commit.

**Blocked by:** [06: Approve and commit one reviewed work unit](06-approve-and-commit-one-reviewed-work-unit.md), [07: Run serial tickets with handoffs and QA](07-run-serial-tickets-with-handoffs-and-qa.md).

**Status:** ready-for-agent

- [ ] In a two-ticket fixture where both tickets edit the same file, the second writer cannot start while the first ticket's reviewed edits lack their approved commit. Review alone, an unrelated commit, or an unknown commit outcome cannot clear the pause.
- [ ] The developer can pause or stop without committing. No commit happens automatically, and plain resume does not start the next writer while the gate is pending.
- [ ] The first ticket's approved commit lets the next ticket start from that history with a fresh session and handoff. The final Git history contains one separately approved commit per edited ticket, not a combined feature commit.
- [ ] Read-only tickets and plain-directory workflows do not require a Git commit gate.

**Source:** [M6 spec](../spec.md) · M6-AC-02, M6-AC-03
