# M1 — Dedicated Provider Management

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management)

## Scope

- Implement Anthropic Messages, OpenAI Responses and configurable OpenAI-compatible custom API instances.
- Many accounts per provider, many custom endpoints, credential references/keychain strategy, model catalog/capability probes, route pinning, provider-reported vs observed/configured quota, cooldown/rate limit, usage/cost logs.

## Acceptance criteria

- two accounts on one provider are isolated, two custom endpoints are distinct, unsupported tool calling fails clearly, and quota unknown stays `unknown`.

See the [shared M0–M7 requirements](README.md).
