# 01: Run a chosen ChatGPT model without an API key

**What to build:** A developer can sign in through the official ChatGPT browser flow, list live models for the active connection, choose one, and receive a streamed response in `thras` without an API key.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] Browser consent establishes one active ChatGPT connection. Scripted CLI tests cover invalid callback state, identity verification, and missing plan permission. Tokens are stored locally under the user's control and never printed or written to session data.
- [x] Listing uses the active connection's inference credential, shows the current listable model IDs, and does not call inference or present stale/configured entries as live. A failed listing is explicit.
- [x] A chosen model completes one streamed Responses request using the plan credential against the documented OpenAI origin and preview contract. The CLI indicates the billing path without revealing credentials.
- [x] With no API key configured, the plan route works against the scripted provider. With an ambient API key present, a failed plan request does not use it or switch billing paths. The existing M0 API-key path remains unchanged.

[Parent spec](../spec.md) · [ADR-0008](../../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md) · Covers the first slice of M1-AC-01 and M1-AC-02.

## Comments

- Offline contract verified through the `thras` subprocess with scripted browser consent, signed JWKS fixtures and scripted HTTP. Red → green covered invalid callback state, successful private login, fresh and failed catalogs, chosen-model streaming without a key, workspace/symlink credential-store refusal, same-account re-consent, refresh-token redaction and no fallback after a preview HTTP failure with an ambient key. The focused tests also cover invalid signatures, issuer, audience, nonce and expiry; the full suite preserves M0 API-key behavior. Checks: `go test ./cmd/thras -run '^TestChatGPT' -count=1`, `go test -count=1 ./...`, `go vet ./...`.
- Verified OpenAI’s [registration](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), [catalog/inference](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference), [preview restrictions](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations) and [terms](https://openai.com/policies/sign-in-with-chatgpt-terms/). The local OSS flow uses dynamic registration, a persisted host ID, and the issued public client ID; no partner API key, pre-issued client ID, client secret, beta header or imported login state is required. `openai-go` v3.67 supports the documented namespace and streaming wire types, and uses the access token as the bearer credential on the fixed public API origin.
- No live login, catalog or inference was attempted. Live acceptance needs explicit authorization and an eligible ChatGPT account/workspace with direct-route preview enabled; purchased-credit use must be disabled for the trial. Eligibility and live rollout are not established by these fixtures (M1-AC-04 stays open). Refresh, sign-out and plan resume belong to ticket 02; the broker end-to-end probe and in-stream limit coverage belong to ticket 03.
