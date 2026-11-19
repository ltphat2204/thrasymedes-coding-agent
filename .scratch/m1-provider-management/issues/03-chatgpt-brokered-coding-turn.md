# 03: Complete a brokered coding turn on the ChatGPT plan

**What to build:** A developer can run a coding turn on the ChatGPT plan using the same Tool Broker and approval rules as M0. The selected model receives tool results and completes the turn without switching billing paths.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md).

**Status:** resolved

- [x] In a scripted CLI run, complete a Responses tool-call/result round trip on the same model route using the preview request and continuation contract.
- [x] The Tool Broker alone can apply an edit or run the developer-configured project check. Denied approvals and incomplete calls have no effects; interruption cannot replay an earlier tool.
- [x] Unsupported tool calling fails a separate opt-in capability probe or coding preflight. Listing a model does not claim capability or perform a probe.
- [x] An in-stream plan-limit error is not a completion. Report it without using an API key, another account, or another endpoint. Show provider-reported usage when available and mark unreported quota `unknown`.

[Parent spec](../spec.md) · Covers the plan-side behavior of M1-AC-01 through M1-AC-03.

## Comments

- Verified through the existing `thras` subprocess seam with scripted browser consent and HTTP. The positive turn reviewed and approved an edit and a developer-configured project check, continuing on the same plan account, origin and selected model with ordered local history, encrypted reasoning and matching namespaced tool calls/results. Denial returned tool results without effects; missing terminal completion, malformed arguments and interruption did not dispatch pending tools or replay an approved edit.
- `thras models probe --provider chatgpt --model MODEL` is a separate opt-in inference request on the plan. It requires a completed namespaced synthetic tool call and never executes it or reads workspace history. Listing still does not infer or claim capability.
- Structured SSE `error` and `response.failed` (and HTTP 429) fail the turn without retry or billing fallback. Plan limit cooldown honors `Retry-After` up to five seconds (one-second default; cancelable) without implying a quota reset. Safe request IDs, known error codes and reported token counts are retained when available; unreported plan quota is `unknown`. No live requests were made and the live acceptance gate remains open.
