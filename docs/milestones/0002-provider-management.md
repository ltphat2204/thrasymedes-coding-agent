# M1 — Dedicated Provider Management

**Status:** Follow-up implementation complete; offline CLI tests pass. The previous revision's [live `gpt-6-luna` trial](../../evals/bug-04/live-chatgpt-luna-evidence.md) remains historical evidence for the tested revision; it does not verify the account-selection follow-up.

[PRD](../spec/0001-go-coding-harness/prd.md#product-requirements) · [ATS milestone](../spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management) · [Provider decision](../adr/0008-use-chatgpt-plan-for-openai-inference.md) · [Working spec](../../.scratch/m1-provider-management/spec.md)

## Scope

- **ChatGPT:** Keep multiple verified registrations with isolated credentials and stable, non-secret account IDs. Only explicit user selection changes the active account. Catalog, refresh, inference, and logout use only that account. Logout clears its credentials without affecting or activating another registration. Never rotate or pool plan usage.
- **Custom APIs:** Configure named OpenAI-compatible Chat Completions endpoints with separate credentials. Require explicit route and model selection for each new `run` or `chat`; no native Anthropic adapter or Claude login. The M0 API-key path is unchanged and is not a fallback.
- **Model discovery and session pinning:** Fetch catalogs independently for the selected ChatGPT account or custom endpoint. Accept an explicit model ID when a custom endpoint cannot list models. Pin the resolved account, endpoint, and model through resume. Refuse resume with a different active ChatGPT account before inference.
- **Legacy pools:** Reject explicitly selected or default `round_robin` routes before network or cursor access, with migration guidance. Never choose a pool member or fall back. Leave cursor files untouched; resume former pool sessions through their concrete saved route.
- Preserve credential isolation, quota provenance, rate-limit cooldowns, and usage reporting.

## Acceptance criteria

- **M1-AC-01:** Offline CLI tests cover two saved ChatGPT registrations with different catalogs and isolated credentials; explicit selection; active-only list, refresh, inference, and sign-out; no automatic activation; and refusal to resume under the wrong active account before inference.
- **M1-AC-02:** Offline CLI tests cover explicit ChatGPT/custom endpoint and model selection, independent catalog fetches, custom model IDs when listing is unsupported, protocol-scoped routing, and pinned resume.
- **M1-AC-03:** Offline CLI tests cover legacy pool rejection both explicitly and as a default, before network and cursor writes; old cursor preservation; no member selection/fallback; and former-pool concrete-route fixture resume after alias removal. Exercise brokered streaming continuations on both protocols and report unavailable quota as `unknown`.
- **M1-AC-04:** With explicit authorization, run [BUG-04](../../evals/bug-04/live-m0.md) using included ChatGPT plan usage and no API key. Record the approved check, independent verifier, follow-up on resume, metrics, and failure review. The same run can close the outstanding M0 live gate if it satisfies M0's criteria.

Offline evidence for this follow-up is the scripted CLI suite and [implementation ticket 08](../../.scratch/m1-provider-management/issues/08-select-provider-account-and-model-manually.md). The [custom coding fixture](../../evals/custom-chat-coding/evidence.md), [scripted BUG-04 checks](../../evals/bug-04/m0-evidence.md), and [live-trial result](../../evals/bug-04/live-chatgpt-luna-evidence.md) remain historical evidence for their tested revision; do not treat them as verification of the changed account-selection behavior.

See the [shared M0–M7 requirements](README.md).
