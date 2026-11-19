# 02: Refresh, sign out, and resume the pinned ChatGPT session

**What to build:** A developer can keep using the same ChatGPT connection across token refresh, reopen a session on its original model route, and sign out without exposing credentials or allowing another identity to reopen the session.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md).

**Status:** resolved

- [x] A reopened session uses the same resolved provider account, endpoint, and model even after defaults or the catalog change. The session contains no tokens.
- [x] Refresh and reauthorization preserve the verified identity. Script expired and revoked credentials and concurrent refresh attempts; no request switches to another identity or billing path.
- [x] Sign-out stops new plan requests, attempts remote revocation per OpenAI's account contract, and clears the local tokens. If revocation is unconfirmed, report that distinction.
- [x] A different signed-in identity cannot resume the old session. The error is actionable and occurs before inference.

[Parent spec](../spec.md) · Covers M1-AC-01 and the persisted model-route behavior used by M1-AC-03.

## Comments

- [Scripted subprocess CLI evidence](../../../cmd/thras/chatgpt_lifecycle_test.go): resume infers the pinned ChatGPT route, never consults the catalog, ignores an ambient API key, and refuses changed flags or an invalid saved endpoint without appending. A saved session resumes after credential rotation on the same account, endpoint, and model; the old history remains intact and replacement tokens are absent from output, history, and model input.
- Scripted expiry plus concurrent catalog/inference caused one rotating refresh with the issued client, and both calls used its replacement. A terminal refresh error stopped new requests and allowed reauthorization only as the same verified subject and client. A reduced OAuth grant stopped plan use without falling back. A different, near-expiry active account was refused before refresh or inference; signing back into the original registration permitted resume.
- Sign-out used OpenAI discovery and a same-origin, redirect-refusing revocation POST. Scripted cases verified success, backoff followed by success, bounded repeated failure, off-origin discovery, and redirects. Local sign-out prevented an already-open conversation from starting another request even when remote revocation was unconfirmed. Returning sign-in reused the issued client without the former ID-token hint.
- Red → green included saved provider inference, concurrent refresh, same-registration reauthorization, logout, account-switch refusal, and explicit loss of refresh scope. Passed `go test ./cmd/thras -run 'TestChatGPT|Test.*Resume' -count=1`, `go test ./... -count=1`, `go vet ./...`, and `go test -race ./cmd/thras -run 'TestChatGPT(Concurrent|ResumeRefresh|Logout)' -count=1` on the merged M1-05 base. No live account or model calls; ticket 03 retains Responses tool behavior, ticket 06 retains custom saved-route dispatch, and live M1 acceptance remains open.
