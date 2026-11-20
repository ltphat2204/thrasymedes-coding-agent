# 09: Verify the selected ChatGPT account in a live BUG-04 trial

**Status:** resolved

**What to verify:** The explicit account-selection follow-up meets M1-AC-04 on the current revision. The [prior live trial](04-verify-live-bug-04-on-chatgpt-plan.md) remains valid for its tested revision and for M0; it does not verify this change.

**Prerequisites met:** The operator authorized the trial and confirmed included plan usage and purchased-credit settings. The selected account had direct-route preview access.

- [x] Follow the [live runbook](../../../evals/bug-04/live-m0.md#chatgpt-plan-m1-ac-04). Use included plan usage only, disable purchased credits for the app, and leave `OPENAI_API_KEY` unset. Save the authorized registration, explicitly activate it with `accounts use`, confirm its active ID, and select a model from its live catalog.
- [x] Complete BUG-04 with the approved project check and independent verifier. Resume on the same active account and pinned model without replaying tools.
- [x] Record the harness revision, deterministic results, redacted route and usage evidence, outcomes, metrics, and failure review. If access or plan usage blocks the run, record the blocker and leave M1-AC-04 open. Do not fall back to another route.

[Implementation ticket](08-select-provider-account-and-model-manually.md) · [M1 acceptance criteria](../../../docs/milestones/0002-provider-management.md#acceptance-criteria)

## Comments

- [Live M1-AC-04 evidence](../../../evals/bug-04/live-chatgpt-luna-account-selection-evidence.md): passed with `gpt-6-luna` on `7d1087c`. The approved check and independent verifier passed, and pinned resume produced no tool events or workspace changes.
