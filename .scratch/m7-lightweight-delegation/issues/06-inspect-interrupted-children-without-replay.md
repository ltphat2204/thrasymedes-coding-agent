# 06: Inspect interrupted children without replay

**What to build:** Stop a running delegation or reopen its evidence after a crash without repeating a side effect or losing what is known about an approved edit. See the [M7 spec](../spec.md).

**Blocked by:** [03: Delegate one approved writer](03-delegate-one-approved-writer.md).

**Status:** ready-for-agent

- [ ] Cancelling the parent stops active children and children waiting for a lease; a cancelled waiter starts no new work. Once termination completes, competing runs can take the lease. Completed child edits and approval records are not rolled back.
- [ ] Interrupt an approved edit after its start but before its result is durable. Local `thras delegate status SESSION_ID` links the unfinished child to the parent, reports it as interrupted, and identifies the started edit as an unknown tool outcome without contacting the provider.
- [ ] The child is not a resumable top-level task and is not picked as the latest session to resume. Reopening the parent neither recreates a child nor replays any completed or unknown action.
- [ ] Scripted CLI tests use observed start and wait boundaries to verify cancellation, crash recovery, lease release, and no replay. Inspect resulting files independently; a missing result does not prove success, failure, or rollback (M7-AC-04).
