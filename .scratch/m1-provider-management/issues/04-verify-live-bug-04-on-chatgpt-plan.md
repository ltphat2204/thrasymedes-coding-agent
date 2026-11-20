# 04: Run live BUG-04 with included ChatGPT usage

**What to build:** A maintainer can verify that Thrasymedes fixes the pinned BUG-04 fixture, runs the approved project check, and resumes on the same model route using included ChatGPT plan usage rather than API-key quota.

**Blocked by:** [02 — Refresh, sign out, and resume the pinned ChatGPT session](02-resume-the-pinned-chatgpt-session.md) and [03 — Complete a brokered coding turn on the ChatGPT plan](03-chatgpt-brokered-coding-turn.md).

**Status:** resolved

[Issue 09](09-verify-live-selected-chatgpt-account.md) tracks live verification of the explicit account-selection follow-up.

- [x] Obtain explicit authorization for the live attempt. Use one eligible ChatGPT account, disable purchased-credit use for the app, and leave the API key unset. List live models and choose one before the trial.
- [x] Capture the failing baseline. Review and approve the exact edit and project check. Verify the resulting patch scope and pass the independent verifier outside the agent workspace.
- [x] Reopen the session and complete a follow-up using the pinned route without replaying the edit or check.
- [x] Record deterministic test results, live configuration and timing, model/tool calls, approvals, changed files, reported usage and cost when known, and a failure review. Keep raw traces private.
- [x] If eligibility, preview access, or plan usage blocks the trial, record the blocker and leave the gate open. Reuse a passing run for M0 only if it meets M0's separate criteria.

[Parent spec](../spec.md) · [BUG-04 runbook](../../../evals/bug-04/live-m0.md) · Verifies M1-AC-04. The custom endpoint tickets do not block this trial.

## Comments

- Offline readiness on `f7f4b12`: `go test -count=1 -v -run '^TestBUG04ReadApproveEditApproveCheckAndResume$' ./cmd/thras` passed against the scripted loopback Responses endpoint (5 scripted requests, 3 completed tools, 2 PTY approvals, independent verifier passed, same-session follow-up with 0 resumed tools). `node --test evals/bug-04/regression.test.mjs` passed all 7 tests, including the expected baseline rejection and reference-fix checks. These are deterministic results, not live ChatGPT evidence.
- **Before authorization:** This task did not authorize a live attempt. Eligibility, direct-route preview access, included plan usage, and the app's purchased-credit setting were not checked. No browser, account inspection, login/config changes, live API calls, or Core inference were performed. After explicit authorization, one eligible operator must confirm the preview and usage settings (plan use enabled, purchased credits off), keep `OPENAI_API_KEY` unset, sign in and select a live model, then perform the TTY-approved run, independent verification, pinned resume, and evidence capture in the runbook. No live attempt or acceptance result existed at that stage.
- **Live acceptance passed:** See the [redacted `gpt-6-luna` evidence](../../../evals/bug-04/live-chatgpt-luna-evidence.md). The authorized run also satisfies the separate M0 live criteria.
