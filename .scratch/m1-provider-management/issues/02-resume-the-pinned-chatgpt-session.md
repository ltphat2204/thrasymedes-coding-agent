# 02: Refresh, sign out, and resume the pinned ChatGPT session

**What to build:** A developer can keep using the same ChatGPT connection across token refresh, reopen a session on its original model route, and sign out without exposing credentials or allowing another identity to reopen the session.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md).

**Status:** ready-for-agent

- [ ] A reopened session uses the same resolved provider account, endpoint, and model even after defaults or the catalog change. The session contains no tokens.
- [ ] Refresh and reauthorization preserve the verified identity. Script expired and revoked credentials and concurrent refresh attempts; no request switches to another identity or billing path.
- [ ] Sign-out stops new plan requests, attempts remote revocation per OpenAI's account contract, and clears the local tokens. If revocation is unconfirmed, report that distinction.
- [ ] A different signed-in identity cannot resume the old session. The error is actionable and occurs before inference.

[Parent spec](../spec.md) · Covers M1-AC-01 and the persisted model-route behavior used by M1-AC-03.
