# 06: Assign new sessions round-robin across custom endpoints

**What to build:** A developer chooses a model alias for an explicitly configured pool of compatible, authorized custom endpoints. New sessions take turns across those endpoints without a manual choice, and each session stays on its assigned model route.

**Blocked by:** [02 — Refresh, sign out, and resume the pinned ChatGPT session](02-resume-the-pinned-chatgpt-session.md), for persisted model routes, and [05 — List and run a model on a custom endpoint](05-run-a-model-on-a-custom-endpoint.md).

**Status:** ready-for-agent

- [ ] With two compatible custom routes configured, independent `thras` invocations assign new sessions A, B, A and show the resolved endpoint and model without credentials. Concurrent starts serialize assignment; each endpoint receives only its own credential.
- [ ] Skip disabled or incompatible members and fail clearly when no eligible route remains. Reject duplicate routes and ChatGPT registrations. Pool members must be authorized for load balancing, not proxies for plan rotation or provider-limit bypass.
- [ ] Listing, probing, retries, and resume do not consume another assignment. Changing pool membership or encountering a rate limit cannot move an existing session to another route. A missing pinned route is an error.

[Parent spec](../spec.md) · [ADR-0008](../../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md) · Covers custom assignment and pinning in M1-AC-03.
