# 05: List and run a model on a custom endpoint

**What to build:** A developer can configure a trusted OpenAI-compatible Chat Completions endpoint, see its live model catalog, and stream a reply using a chosen model and credentials scoped to that endpoint.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md), for the shared model and route selection path.

**Status:** resolved

- [x] A named endpoint resolves its own credential reference. It does not use ChatGPT tokens or forward credentials on redirects; diagnostics are redacted.
- [x] Listing fetches the endpoint's current catalog with the inference credential but does not make an inference request. Unsupported listing is explicit and still allows an explicitly configured model ID.
- [x] A selected model produces a streamed Chat Completions reply. Scripted CLI tests verify the destination, credential scope, and selected model.
- [x] An unavailable endpoint or invalid model fails clearly; no alternate endpoint or billing path is used.

[Parent spec](../spec.md) · Covers custom discovery and selection in M1-AC-02; enables M1-AC-03.

## Comments

- Configure a named `openai-chat-completions` provider, its account with a dedicated `env:` credential reference, and a single model route in trusted user `~/.config/thras/config.yaml` ([FSD §15](../../../docs/spec/0001-go-coding-harness/fsd.md#15-configuration)). For example, `thras models list --endpoint lab-a` fetches that endpoint's catalog; `thras run --model custom-a 'question'` runs the configured model without consulting the catalog. This slice accepts HTTPS or numeric loopback HTTP, does not trust workspace config for credential destinations, and requires an unambiguous enabled account for endpoint-only listings.
- [Scripted subprocess coverage](../../../cmd/thras/custom_test.go) (`go test ./cmd/thras -run '^TestCustom' -count=1`) shows changed catalogs across invocations, explicit failure of unsupported listing, a successful stream without listing, exact API prefix/model/bearer, prompt and split-delta redaction, pinned concrete route, reported usage, rejection of an incomplete stream, and redacted redirect/authorization/service/model failures without another HTTP destination. Red → green included unsupported CLI listing, custom selection incorrectly targeting the built-in Responses route, and HTTP 503 incorrectly classified by an upstream model error code. The test transport cannot reach a live provider.
- No live calls were made. Round-robin and saved custom route resolution are ticket 06; Chat tool-call projection and the brokered coding fixture are ticket 07. This adapter requires a valid Chat finish reason and `[DONE]` for text completion; it does not dispatch tool calls in this slice.
