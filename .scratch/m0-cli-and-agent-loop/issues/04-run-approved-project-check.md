# 04: Run an approved project check

**What to build:** In a trusted disposable workspace, a developer can review and approve the project check they configured, then see its exit status and bounded output in the session. The agent can request the check but cannot choose its command.

**Blocked by:** 03 — Review and apply an approved edit.

**Status:** resolved

- [x] Reuse the approval flow to show the configured executable, fixed arguments, and workspace before every run. The model cannot override them or the execution environment. Do not evaluate through a shell or pass provider credentials to the child process.
- [x] Warn that the check runs with the developer's privileges and is not OS-sandboxed. Do not expose arbitrary model-selected commands.
- [x] Approved checks have bounded execution and output. The user and model can distinguish a passing test, a failing test, and failure to start the process.
- [x] Deterministic CLI tests show denied and unattended requests start no process, and cancellation stops an active check and prevents later tool calls without claiming that effects were undone. Approval and observed execution outcomes appear in the session.

[Parent spec](../spec.md) · Supports M0-AC-01 and M0-AC-02.

## Comments

Resolved by `9832369` and `19e648b` with review fixes through `cb0f34c`. See [integration verification](../../../evals/bug-04/m0-evidence.md).
