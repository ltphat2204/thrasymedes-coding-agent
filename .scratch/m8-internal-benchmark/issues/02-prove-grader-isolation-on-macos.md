# 02: Prove grader isolation on macOS

**What to build:** Show that the real CLI and its project processes can access the current fixture but cannot read the maintainer's private grading materials. See the [M8 spec](../spec.md).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Use a dedicated macOS account or, if account separation is insufficient, a VM. Demonstrate with inert files that the CLI and agent-launched project processes cannot read graders, reference fixes, or the private holdout manifest.
- [ ] Confirm the maintainer can grade independently and the agent receives only current task inputs, not oracle output. Demonstrate this with the workspace profiles used by the benchmark, including a plain directory that allows approved project processes.
- [ ] Record the tested setup and how to reproduce the check. An unproven or failed boundary blocks live runs; do not use real secrets or live inference to test it (M8-AC-01).

This host has one interactive macOS account, no existing Tart or Lima installation, and no noninteractive administrator access. Evidence from the current account does not satisfy this ticket.
