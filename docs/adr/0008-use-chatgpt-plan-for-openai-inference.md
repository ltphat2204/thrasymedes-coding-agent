# Use the official ChatGPT plan flow for OpenAI inference

**Status:** Accepted.

M1 supports [Sign in with ChatGPT for local open-source apps](https://developers.openai.com/siwc/token-sharing-open-source) and calls the public Responses API directly so developers can test with included plan usage and Thrasymedes retains its Go loop and Tool Broker. The other M1 route is a configurable OpenAI-compatible Chat Completions endpoint; a native Anthropic adapter and Claude login are out of scope, and [Anthropic does not permit third-party Claude.ai sign-in or credential intermediation](https://code.claude.com/docs/en/legal-and-compliance). Do not reuse another agent's login state or fall back silently to an API key; for live acceptance, disable purchased-credit use in ChatGPT settings before the run.

Keep multiple verified ChatGPT registrations locally, each with isolated credentials and a stable non-secret account ID. Initial sign-in establishes the active registration. Saving another registration with `thras accounts login openai --new` does not activate it; use `thras accounts use openai --account ACCOUNT_ID` to switch explicitly. Listing, refresh, inference and sign-out operate only on the active registration; sign-out clears its credentials and never activates another account. Do not rotate accounts or pool plan usage, as prohibited by the [Sign in with ChatGPT Terms §3.1](https://openai.com/policies/sign-in-with-chatgpt-terms/).

For each new session, use flags or a user-configured direct default to select the active ChatGPT route or a named custom endpoint and model. Fetch catalogs independently from inference; a custom endpoint without catalog support can use an explicitly supplied model ID. Pin the selected route for resume. Reject legacy `round_robin` routes before network access with migration guidance; never select a pool member, update a cursor, or fall back after failure.

[Product requirement](../spec/0001-go-coding-harness/prd.md#product-requirements) · [M1 milestone](../milestones/0002-provider-management.md) · [Go harness boundary](0001-own-the-go-harness.md)
