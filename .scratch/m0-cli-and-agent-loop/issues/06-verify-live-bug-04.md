# 06: Verify M0 on live BUG-04

**What to build:** A maintainer can run the complete M0 CLI flow on the pinned BUG-04 fixture and verify independently that the coding task, approved check, and resume worked. Record what happened without relying on the model's summary.

**Blocked by:** 01 — Pin the BUG-04 fixture and independent verifier; 05 — Chat and resume without replaying actions.

**Status:** ready-for-human

- [x] Run the deterministic CLI suite, including a full read–approve edit–approve check–resume flow using a scripted provider, before attempting live acceptance.
- [ ] With explicit authorization for a live attempt and a configured OpenAI Responses account, record the failing baseline. Let the live model make the approved BUG-04 fix and run the project check through the Tool Broker. No Pi or Node coding-agent process participates.
- [ ] Run the independent verifier outside the agent workspace, review the changed files, and reopen the live session for a follow-up without replaying the edit or check.
- [ ] Capture the required ATS attempt record and failure review: verifier outcome, elapsed time, approvals, model/tool calls, changed files, and reported usage and cost when known. Mark unknown values explicitly and keep raw traces private.
- [x] Report the live exit gate as passed only with live evidence. If the run is unavailable or fails, document the reason and leave live acceptance open.

[Parent spec](../spec.md) · Verifies M0-AC-01 through M0-AC-03.

## Comments

Offline CLI and verifier checks passed; see [evidence and failure review](../../../evals/bug-04/m0-evidence.md). Live work is pending authorization and a usable Responses account. The [M1 ChatGPT plan route](../../../docs/milestones/0002-provider-management.md) is the planned path without API-key quota. See the [live runbook](../../../evals/bug-04/live-m0.md).
