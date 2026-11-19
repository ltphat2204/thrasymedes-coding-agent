# Use the official ChatGPT plan flow for OpenAI inference

**Status:** Accepted.

M1 supports [Sign in with ChatGPT for local open-source apps](https://developers.openai.com/siwc/token-sharing-open-source) and calls the public Responses API directly so developers can test with included plan usage and Thrasymedes retains its Go loop and Tool Broker. The other M1 route is a configurable OpenAI-compatible Chat Completions endpoint; a native Anthropic adapter and Claude login are out of scope, and [Anthropic does not permit third-party Claude.ai sign-in or credential intermediation](https://code.claude.com/docs/en/legal-and-compliance). Do not reuse another agent's login state or fall back silently to an API key; for live acceptance, disable purchased-credit use in ChatGPT settings before the run.

Use one active ChatGPT connection; do not rotate accounts or pool plan usage, as prohibited by the [Sign in with ChatGPT Terms §3.1](https://openai.com/policies/sign-in-with-chatgpt-terms/). Instead, allow opt-in round-robin assignment of **new sessions** across compatible custom endpoints whose operators authorize balancing. Pin the chosen route for the session. This distributes workload without combining subscriptions, bypassing provider limits, or transferring in-flight work after a failure.

[Product requirement](../spec/0001-go-coding-harness/prd.md#product-requirements) · [M1 milestone](../milestones/0002-provider-management.md) · [Go harness boundary](0001-own-the-go-harness.md)
