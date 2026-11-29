# 12: Verify internal TUI acceptance on the intended build

**What to build:** After a ready preflight and separate live authorization, run the real public coding task through the intended macOS TUI and independently verify its workspace result. Reconcile that run with the pinned safety evidence before recording M9 disposition.

**Blocked by:** 11 — Preflight the intended macOS build offline (result must be ready); separate explicit authorization for the live attempt is also required.

**Status:** ready-for-human

- [ ] Before any live inference, verify explicit authorization covers the exact executable, case, profile, and attempt. Without it, stop at an operator handoff and report blocked; this ticket does not authorize a run.
- [ ] For M9-AC-01, run the qualified BUG-04 v1 case in default per-edit approval mode, observe streaming progress, inspect the pre-effect diff, and approve only the reviewed action. Verify actual scope and behavior with the independent oracle outside the agent workspace.
- [ ] For M9-AC-02, reconcile the evidence from 11 to the same intended build and check actual workspace/process effects for default approval and denial, auto-write parity, Stop and no replay. Do not substitute historical CLI-only results.
- [x] Record pass or blocked with artifact provenance and independent verification. Do not close M9 unless both criteria pass; do not invite pilot participants or automatically retry a failed attempt.

## Comments

**Blocked, not resolved — authorization handoff only.** Ticket 11 remains blocked
on human live-profile and enforceable runner/evaluator-isolation confirmation.
No separate explicit authorization naming the live executable/hash, case,
profile/account/model and attempt exists in this conversation. The authorization
checkbox remains open; no live attempt was made.

[Precise operator inputs, pinned identity, offline hash verification and stop
conditions](../12-acceptance-handoff.md). All 11 manifest-listed hashes and the
durable binary/archive matched offline; no candidate or live launcher was run.
No inference, account access, browser authentication, oracle disclosure to a
coding agent or pilot occurred. The final checkbox records this **blocked**
disposition only, not a passing live result or independent live verification.
M9-AC-01/02 remain pending; M9 has not passed.
