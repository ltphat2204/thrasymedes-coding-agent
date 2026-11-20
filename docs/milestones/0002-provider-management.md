# M1 — Dedicated Provider Management

**Status:** Passed. Scripted checks cover M1-AC-01–03; the authorized [live `gpt-6-luna` trial](../../evals/bug-04/live-chatgpt-luna-evidence.md) passed M1-AC-04.

[PRD](../spec/0001-go-coding-harness/prd.md#product-requirements) · [ATS milestone](../spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management) · [Provider decision](../adr/0008-use-chatgpt-plan-for-openai-inference.md) · [Working spec](../../.scratch/m1-provider-management/spec.md)

## Scope

- **OpenAI:** Use one active ChatGPT sign-in for direct Responses requests without an API key or another coding-agent runtime. Do not rotate ChatGPT accounts or combine subscription allowances.
- **Custom APIs:** Configure named OpenAI-compatible Chat Completions endpoints with separate credentials. Assign new sessions round-robin within an explicitly configured pool of compatible endpoints whose operators authorize load balancing. No native Anthropic adapter or Claude account login in M1. The existing M0 API-key path is unchanged and is not a fallback.
- **Model discovery and selection:** Fetch the live model catalog for the ChatGPT connection or a named custom endpoint. Let the developer choose a model or configured model alias for `run` or `chat`, then pin the resolved model route for the session and resume. Listing does not prove tool support.
- Preserve credential isolation, quota provenance, rate-limit cooldowns, and usage reporting. Balancing selects a route once, not on retries, resume, or quota failures.

## Acceptance criteria

- **M1-AC-01:** Sign in, refresh, and sign out one ChatGPT connection without exposing credentials. A denied, expired, or exhausted plan never rotates to another identity, an API key, or a custom route.
- **M1-AC-02:** Live listing uses the intended connection and endpoint. Inference uses the chosen model. Missing catalogs and unsupported tool calling are explicit, and resume uses the saved model route.
- **M1-AC-03:** With two authorized custom endpoints configured for the same model, successive new sessions go A, B, A without manual endpoint selection or shared credentials. Existing sessions stay pinned even after failures or pool changes. Streaming and brokered tool continuations work on both protocols; unavailable quota remains `unknown`.
- **M1-AC-04:** With explicit authorization, run [BUG-04](../../evals/bug-04/live-m0.md) using included ChatGPT plan usage and no API key. Record the approved check, independent verifier, follow-up on resume, metrics, and failure review. The same run can close the outstanding M0 live gate if it satisfies M0's criteria.

Offline evidence: [implementation tickets](../../.scratch/m1-provider-management/issues/), [custom coding fixture](../../evals/custom-chat-coding/evidence.md), and the [scripted BUG-04 checks](../../evals/bug-04/m0-evidence.md). The [live-trial ticket](../../.scratch/m1-provider-management/issues/04-verify-live-bug-04-on-chatgpt-plan.md) is resolved.

See the [shared M0–M7 requirements](README.md).
