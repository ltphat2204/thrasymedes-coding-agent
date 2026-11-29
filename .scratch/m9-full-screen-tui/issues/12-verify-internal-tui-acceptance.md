# 12: Verify internal TUI acceptance on the intended build

**What to build:** After a ready preflight and separate live authorization, run the real public coding task through the intended macOS TUI and independently verify its workspace result. Reconcile that run with the pinned safety evidence before recording M9 disposition.

**Deferred validation prerequisites:** 11 — a genuinely ready preflight (administrative waiver is not readiness); separate explicit authorization for any live attempt is also required.

**Status:** resolved
**Resolution:** WAIVER — maintainer-requested administrative closure for `v0.1.0-alpha.1`; live acceptance deferred, not passed.

## Original validation checklist (unchecked work is deferred, not passed)

- [ ] Before any live inference, verify explicit authorization covers the exact executable, case, profile, and attempt. Without it, stop at an operator handoff and report blocked; this ticket does not authorize a run.
- [ ] For M9-AC-01, run the qualified BUG-04 v1 case in default per-edit approval mode, observe streaming progress, inspect the pre-effect diff, and approve only the reviewed action. Verify actual scope and behavior with the independent oracle outside the agent workspace.
- [ ] For M9-AC-02, reconcile the evidence from 11 to the same intended build and check actual workspace/process effects for default approval and denial, auto-write parity, Stop and no replay. Do not substitute historical CLI-only results.
- [x] Record pass or blocked with artifact provenance and independent verification. Do not close M9 unless both criteria pass; do not invite pilot participants or automatically retry a failed attempt.

## Historical authorization handoff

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

## Answer

Resolved administratively by the user's explicit request to close the remaining tickets and release: **maintainer-requested WAIVER / deferred live gate**. The prior checklist's prohibition on closing M9 without both criteria passing remains the normal acceptance rule; this is a documented alpha release exception to administrative closure, not a finding that either criterion passed.

No authorized live task was run. M9 live acceptance is **not demonstrated**. M9-AC-01 and M9-AC-02 are unpassed/pending validation; offline rehearsal and hash verification retain their original provenance and do not become live evidence. Ticket 11's administrative resolution does not satisfy its missing profile/isolation prerequisites. Before future acceptance, requalify the exact intended build, confirm operator/provider/model/budget/isolation and obtain a separate explicit bounded live authorization.

M9 is administratively closed for release with validation debt. No inference, sign-in, private evaluation or pilot invitation is authorized by this waiver. [Updated handoff](../12-acceptance-handoff.md) · [milestone](../../../docs/milestones/0011-full-screen-tui.md) · [ATS](../../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).

## Comments

- **Maintainer delivery decision (this change):** close remaining tickets, deliver main, rewrite the README as a usable open-source tool description and create an alpha release. Acceptance execution is deferred, not silently authorized or credited as successful. No architecture or permission change is made.
