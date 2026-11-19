# 01: Run a chosen ChatGPT model without an API key

**What to build:** A developer can sign in through the official ChatGPT browser flow, list live models for the active connection, choose one, and receive a streamed response in `thras` without an API key.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Browser consent establishes one active ChatGPT connection. Scripted CLI tests cover invalid callback state, identity verification, and missing plan permission. Tokens are stored locally under the user's control and never printed or written to session data.
- [ ] Listing uses the active connection's inference credential, shows the current listable model IDs, and does not call inference or present stale/configured entries as live. A failed listing is explicit.
- [ ] A chosen model completes one streamed Responses request using the plan credential against the documented OpenAI origin and preview contract. The CLI indicates the billing path without revealing credentials.
- [ ] With no API key configured, the plan route works against the scripted provider. With an ambient API key present, a failed plan request does not use it or switch billing paths. The existing M0 API-key path remains unchanged.

[Parent spec](../spec.md) · [ADR-0008](../../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md) · Covers the first slice of M1-AC-01 and M1-AC-02.
