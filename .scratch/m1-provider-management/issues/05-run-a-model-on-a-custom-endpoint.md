# 05: List and run a model on a custom endpoint

**What to build:** A developer can configure a trusted OpenAI-compatible Chat Completions endpoint, see its live model catalog, and stream a reply using a chosen model and credentials scoped to that endpoint.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md), for the shared model and route selection path.

**Status:** ready-for-agent

- [ ] A named endpoint resolves its own credential reference. It does not use ChatGPT tokens or forward credentials on redirects; diagnostics are redacted.
- [ ] Listing fetches the endpoint's current catalog with the inference credential but does not make an inference request. Unsupported listing is explicit and still allows an explicitly configured model ID.
- [ ] A selected model produces a streamed Chat Completions reply. Scripted CLI tests verify the destination, credential scope, and selected model.
- [ ] An unavailable endpoint or invalid model fails clearly; no alternate endpoint or billing path is used.

[Parent spec](../spec.md) · Covers custom discovery and selection in M1-AC-02; enables M1-AC-03.
