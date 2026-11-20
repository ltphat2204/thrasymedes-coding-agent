# M1 — Provider Management

Status: version 0.3 follow-up passed on `7d1087c`. [Issue 08](issues/08-select-provider-account-and-model-manually.md) records offline evidence; [issue 09](issues/09-verify-live-selected-chatgpt-account.md) records the [passing live BUG-04 account-selection trial](../../evals/bug-04/live-chatgpt-luna-account-selection-evidence.md). The [prior live trial](../../evals/bug-04/live-chatgpt-luna-evidence.md) remains evidence for its tested revision and M0.

Version: 0.3 · [Milestone](../../docs/milestones/0002-provider-management.md) · [Acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management) · [ADR-0008](../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md)

## Problem Statement

The CLI supports ChatGPT plan usage and named custom endpoints, but automatic route assignment obscures which provider account or endpoint a new session will use. Developers need explicit control over the active ChatGPT registration, endpoint, and model, plus isolated credentials and stable resume behavior. OpenAI's sign-in terms prohibit rotating or pooling ChatGPT subscriptions.

## Solution

Keep multiple verified ChatGPT registrations locally under stable non-secret account IDs and isolated credentials; only explicit selection changes the active registration. For new `run` and `chat` sessions, choose the active ChatGPT route or a named custom endpoint and model via flags or a user-configured direct default. Fetch catalogs independently of inference and allow explicit custom model IDs when listing is unavailable. Pin the concrete route for resume. Reject legacy round-robin routes before network or cursor access, with no fallback. Keep the Tool Broker, M0 approvals, and no-switching rules unchanged.

## User Stories

1. As a developer, I want to sign in to my ChatGPT account in my browser, so that I can grant plan usage without pasting a key or token into `thras`.
2. As a developer, I want the CLI to distinguish signing in from granting plan permission, so that I know why a signed-in account cannot make a request.
3. As a developer, I want to know when a selected route uses my ChatGPT plan and where to manage that usage, so that I can control whether purchased credits are available.
4. As a developer, I want refresh to keep the same provider account and model route, so that an expiring token does not force me to start the task over.
5. As a developer, I want actionable errors for expired, revoked, or missing authorization, so that I can restore access without guessing which credential failed.
6. As a developer, I want to sign out and clear the account's local tokens, so that it cannot be used again without authorization.
7. As a developer, I want multiple verified ChatGPT registrations with isolated credentials and explicit active-account selection, so that I control whose plan each new request uses.
8. As a developer, I want to select a named custom endpoint and model for each new session, so that compatible protocols never cause implicit endpoint or billing-path substitution.
9. As a developer, I want a fresh model list for the ChatGPT connection or a named custom endpoint, so that I don't rely on a bundled or stale catalog.
10. As a developer, I want listing failures reported explicitly and a way to enter a model ID, so that a custom endpoint without a listing API can still be used.
11. As a developer, I want to choose a listed model for `run` or `chat`, so that the model I selected is the one called.
12. As a developer, I want model capability evidence kept separate from listing, so that a model is not advertised as supporting tools merely because it is visible.
13. As a developer, I want the session to preserve its resolved model route even when defaults or the catalog change, so that resume cannot silently choose a different route.
14. As a developer, I want the same approval rules on both protocols, so that neither provider can execute an edit or project check outside the Tool Broker.
15. As a developer, I want interrupted streams and rate limits to leave previously executed tools alone, so that recovery cannot repeat file or process effects.
16. As a developer, I want limit, access, or model errors to stop or cool down the selected route without billing fallback, so that a failure cannot spend a different account's quota.
17. As a developer, I want reported usage, observed limits, and configured budgets distinguished, so that missing remaining quota is shown as `unknown` rather than guessed.
18. As a developer, I want credentials excluded from diagnostics, prompts, session data, and project-check environments, so that inspecting or sharing evidence does not reveal secrets.
19. As a maintainer, I want offline CLI contract tests for both protocols and multiple custom endpoints, so that CI does not depend on a paid plan or custom service.
20. As a maintainer, I want to run BUG-04 and resume it using included plan usage, so that I can verify the real integration without API-key quota.
21. As a maintainer, I want a separate patch verifier, redacted metrics, and a failure review, so that the exit gates depend on evidence rather than the model's summary.
22. As a developer, I want to list saved ChatGPT account IDs and explicitly activate one, so that catalogs, refresh, inference, and sign-out are scoped to the intended registration.
23. As a developer, I want legacy round-robin routes to fail with migration instructions before network or cursor access, so that the CLI never selects an endpoint on my behalf.
24. As a developer, I want sessions created through a former pool to resume using their saved concrete endpoint and model, so that removing the pool does not reroute existing work.

## Implementation Decisions

- **Delivery order.** Start with one complete path: sign in, list the live catalog, select a model, and complete a streamed Responses request with no API key configured. Use this path to check provider preview access early. Complete account lifecycle, tool continuation, resume, and custom endpoint behavior against the milestone criteria before marking M1 passed.
- **Ownership.** The provider module owns sign-in, credential resolution, live catalogs, explicit route selection, and protocol adaptation. The application exposes those operations through `thras`. The Go agent loop owns turns and the Tool Broker owns execution. The existing M0 key path is not a fallback.
- **Sign-in and credential boundaries.** Use OpenAI's official local browser flow with a loopback callback and PKCE. Verify state, the signed identity token and nonce, and granted plan permission. Store multiple registrations locally under stable, non-secret IDs with isolated credentials. Only explicit selection changes the active account. Refresh, listing, and requests use only that account. Sign-out revokes and clears it without changing the active account. A different active account cannot resume a pinned session.
- **Catalog and route behavior.** Fetch the live catalog for the explicitly selected ChatGPT account or custom endpoint with its inference credential; show listable OpenAI slugs or custom IDs, never configured substitutes. Listing does not make an inference request; capability probes are separate and opt-in. `run`/`chat` support `--provider chatgpt --model ID` and `--endpoint NAME --model ID`; custom model IDs remain valid when listing is unavailable. Keep OpenAI origins fixed; resolve custom credentials only for the trusted endpoint and never forward them on redirects. Redact credentials in errors and diagnostics.
- **Legacy pools and session pinning.** Reject `round_robin` routes whether explicitly selected or configured as default, before network or cursor access. Give migration instructions; never select a member or fall back. Leave cursor files untouched. Persist and resume the resolved account, endpoint, and model. A former pool session remains resumable when its concrete route is configured, even after the pool alias is removed.
- **Wire behavior.** The plan route streams non-stored Responses requests using the local history and namespaced broker tools, omitting unsupported preview fields. Custom routes stream Chat Completions and correlate complete assistant tool calls with tool-result messages. Dispatch only complete calls from a successfully completed model response through the existing broker. Preserve cancellation, approval, and no-replay behavior.
- **Limits and evidence.** Respect provider and shared limits and bounded cooldown; a partial stream or plan-limit error is not completion. Never retry a failed or exhausted session through another account, endpoint, or billing path. Report provider usage when present, keep observed and configured limits separate, and estimate cost only with a maintained pricing source. Point developers to ChatGPT usage settings for plan and purchased-credit controls; the provider enforces them.

## Testing Decisions

- Use the public `thras` CLI as the primary seam, following the existing M0 subprocess tests with scripted HTTP and isolated workspace, home, and session state. Simulate browser consent and OAuth responses with test-only wiring. Don't add a production override for OpenAI origins to support tests. Assert on observable CLI output, exit status, destination and request contract, saved route identity, and file or process effects—not provider internals.
- **M1-AC-01:** Script two registrations with different catalogs and credentials. Verify explicit selection, active-only catalog/refresh/inference/logout, no automatic activation, and refusal to resume with the wrong account before inference. Cover bad state, missing permission, revoked credentials, and plan limits.
- **M1-AC-02:** Verify fresh catalog fetches, explicit ChatGPT or endpoint/model selection, custom model IDs without listing support, correct inference destination, and pinned resume after a user-configured direct default changes. Listing makes no inference request; unsupported tool calling remains separate evidence.
- **M1-AC-03:** Verify explicit and default legacy pools fail before network/cursor access, preserve existing cursor bytes, and never select a member or fall back. Resume an old session on its concrete custom route after removing its former pool alias. Exercise brokered streaming on both protocols, interruption/no replay, and `unknown` quota.
- **M1-AC-04:** With explicit live trial authorization and an eligible ChatGPT account, disable purchased-credit use for the app and leave the API key unset. Explicitly activate the authorized registration, confirm its active ID, and select a model from its live catalog. Run pinned BUG-04, obtain the approved project-check result, run the independent verifier outside the workspace, and resume for a follow-up without replay. Record deterministic results, elapsed time, model/tool calls, approvals, changed files, available usage/cost evidence, and a failure review. If the account or preview route is unavailable, record the blocker and leave the gate open. M0 remains passed on its existing evidence.

## Out of Scope

- Native Anthropic adapter, Claude account login, additional native provider types, custom Responses dialects, or imported login state from another coding agent.
- ChatGPT subscription pooling, account rotation, automatic custom endpoint assignment, or rerouting to consume another subscription after exhaustion.
- New built-in OpenAI API-key management, automatic provider or billing fallback, guessed quota, or purchasing credits through the CLI.
- Hosted integrations, a model-picker TUI, a new coding-agent runtime, expanded tool execution, or an OS sandbox.

## Further Notes

- [PR-02](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements), [SR-02](../../docs/spec/0001-go-coding-harness/srs.md#sr-02), [FSD provider behavior](../../docs/spec/0001-go-coding-harness/fsd.md#67-provider-management-dedicated-early-milestone-m1), and the [glossary](../../GLOSSARY.md) are the maintained sources for requirements, behavior, and terminology.
- Follow [OpenAI's sign-in terms](https://openai.com/policies/sign-in-with-chatgpt-terms/), [sign-in contract](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), and [Responses preview restrictions](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations). Keep the [Go ownership](../../docs/adr/0001-own-the-go-harness.md) and [Tool Broker](../../docs/adr/0002-broker-all-tool-execution.md) boundaries intact.
- The [BUG-04 runbook](../../evals/bug-04/live-m0.md) describes the fixture, verifier, and attempt record. [M0 evidence](../../evals/bug-04/m0-evidence.md) is deterministic only; it does not establish account eligibility or live acceptance.
