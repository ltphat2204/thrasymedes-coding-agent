# M1 — Provider Management

Status: implemented; deterministic verification and the [live BUG-04 trial](../../evals/bug-04/live-chatgpt-luna-evidence.md) passed.

Version: 0.2 · [Milestone](../../docs/milestones/0002-provider-management.md) · [Acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management) · [ADR-0008](../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md)

## Problem Statement

The CLI's only live route requires OpenAI API quota, which I don't have for the BUG-04 trial. I need to test using included ChatGPT plan usage. I also want workload distributed automatically, without picking an account or endpoint for every task. OpenAI's sign-in terms rule out rotating or pooling ChatGPT subscriptions; balancing must be confined to independently authorized custom capacity. I still need live model discovery and a predictable model route when I reopen a session.

## Solution

Use one active official ChatGPT sign-in for direct Responses requests and the BUG-04 trial. Add named custom OpenAI-compatible Chat Completions endpoints with independent credentials, and assign new sessions round-robin within an explicitly configured custom route pool. Let the developer fetch live model catalogs and choose a model or model alias, not a pool member. Pin the actual model route for the session. Keep the Tool Broker, M0 approvals, and no-fallback rules unchanged.

## User Stories

1. As a developer, I want to sign in to my ChatGPT account in my browser, so that I can grant plan usage without pasting a key or token into `thras`.
2. As a developer, I want the CLI to distinguish signing in from granting plan permission, so that I know why a signed-in account cannot make a request.
3. As a developer, I want to know when a selected route uses my ChatGPT plan and where to manage that usage, so that I can control whether purchased credits are available.
4. As a developer, I want refresh to keep the same provider account and model route, so that an expiring token does not force me to start the task over.
5. As a developer, I want actionable errors for expired, revoked, or missing authorization, so that I can restore access without guessing which credential failed.
6. As a developer, I want to sign out and clear the account's local tokens, so that it cannot be used again without authorization.
7. As a developer, I want one active ChatGPT connection with no automatic account switch, so that I know whose plan a request will use.
8. As a developer, I want independently authorized custom endpoints with their own credentials, so that I can distribute new sessions without mixing authentication or manually choosing an endpoint.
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
22. As a developer, I want consecutive new sessions to take turns across compatible custom routes even in separate CLI invocations, so that traffic is distributed predictably.
23. As a developer, I want a clear error if a pool has no eligible route, so that the CLI does not choose an unrelated endpoint or subscription.
24. As a developer, I want to see the actual assigned endpoint and model without secret values, so that I can understand an automatic selection.

## Implementation Decisions

- **Delivery order.** Start with one complete path: sign in, list the live catalog, select a model, and complete a streamed Responses request with no API key configured. Use this path to check provider preview access early. Complete account lifecycle, tool continuation, resume, and custom endpoint behavior against the milestone criteria before marking M1 passed.
- **Ownership.** The provider module owns sign-in, credential resolution, live catalogs, route assignment, and protocol adaptation. The application exposes those operations through `thras`. The Go agent loop owns turns and the Tool Broker owns execution. The existing M0 key path is not a fallback.
- **Sign-in and credential boundaries.** Use OpenAI's official local browser flow with a loopback callback and PKCE. Verify state, the signed identity token and nonce, and granted plan permission. Store one active connection's tokens locally under the user's control; refresh only that identity, and clear its tokens on sign-out. Replacing the login never lets a different identity resume old sessions. Keep OpenAI origins fixed; resolve custom credentials only for the trusted endpoint and never forward them on redirects. Redact credentials in errors and diagnostics.
- **Catalog and route behavior.** Fetch the live catalog for the requested connection or endpoint with its inference credential; show listable OpenAI slugs or custom IDs, never configured substitutes. Listing does not make an inference request; capability probes are separate and opt-in. A custom pool alias selects the configured compatible model and endpoint automatically; listing per endpoint is for discovery, not a manual account-selection step.
- **Round-robin and session pinning.** Only explicitly configured and authorized custom routes are eligible. Exclude disabled or incompatible members; reject duplicate routes or ChatGPT registrations; fail clearly when none remain. Assign once when a new session starts, with ordering shared across CLI invocations and serialized across concurrent starts. Persist, show, and resume the resolved account, endpoint, and model. Pool edits, retries, failures, and resume never reassign existing sessions. The pool distributes new sessions, not tokens or quota.
- **Wire behavior.** The plan route streams non-stored Responses requests using the local history and namespaced broker tools, omitting unsupported preview fields. Custom routes stream Chat Completions and correlate complete assistant tool calls with tool-result messages. Dispatch only complete calls from a successfully completed model response through the existing broker. Preserve cancellation, approval, and no-replay behavior.
- **Limits and evidence.** Respect provider and shared limits and bounded cooldown; a partial stream or plan-limit error is not completion. Never retry a failed or exhausted session through another account, endpoint, or billing path. Report provider usage when present, keep observed and configured limits separate, and estimate cost only with a maintained pricing source. Point developers to ChatGPT usage settings for plan and purchased-credit controls; the provider enforces them.

## Testing Decisions

- Use the public `thras` CLI as the primary seam, following the existing M0 subprocess tests with scripted HTTP and isolated workspace, home, and session state. Simulate browser consent and OAuth responses with test-only wiring. Don't add a production override for OpenAI origins to support tests. Assert on observable CLI output, exit status, destination and request contract, saved route identity, and file or process effects—not provider internals.
- **M1-AC-01:** Script sign-in, refresh and sign-out; check secure output and state. Cover bad state, missing plan permission, revoked credentials and in-stream plan limits. Refresh leaves the original route intact; a different identity cannot resume it. Verify failures cannot invoke another identity, an ambient API key, or a custom route.
- **M1-AC-02:** Change a scripted catalog between listings; verify freshness, correct destination and credential, and no inference from listing. Assert that inference uses the selected model. Exercise failed listing, explicit custom IDs, and unsupported tool calling.
- **M1-AC-03:** Start separate CLI sessions with two authorized custom routes; observe A, B, A and distinct credentials for the same model ID. Check concurrent assignment, empty pools, disabled or incompatible members, and rejection of ChatGPT registrations. Resume with changed defaults or pool membership and verify no rerouting or extra assignment, even after a failure. Exercise brokered streaming on both protocols and a scripted custom coding fixture; check denial, interruption, no tool replay, and `unknown` for unprovided quota.
- **M1-AC-04:** With explicit live trial authorization and an eligible ChatGPT account, disable purchased-credit use for the app and leave the API key unset. Run pinned BUG-04, obtain the approved project-check result, run the independent verifier outside the workspace, and resume for a follow-up without replay. Record deterministic results, elapsed time, model/tool calls, approvals, changed files, available usage/cost evidence, and a failure review. If the account or preview route is unavailable, record the blocker and leave the gate open. The same qualifying run can close M0's open live gate.

## Out of Scope

- Native Anthropic adapter, Claude account login, additional native provider types, custom Responses dialects, or imported login state from another coding agent.
- ChatGPT subscription pooling, round-robin account rotation, or rerouting to consume another subscription after exhaustion. Custom balancing must not include endpoints that proxy those subscriptions or bypass upstream limits.
- New built-in OpenAI API-key management, automatic provider or billing fallback, guessed quota, or purchasing credits through the CLI.
- Hosted integrations, a model-picker TUI, a new coding-agent runtime, expanded tool execution, or an OS sandbox.

## Further Notes

- [PR-02](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements), [SR-02](../../docs/spec/0001-go-coding-harness/srs.md#sr-02), [FSD provider behavior](../../docs/spec/0001-go-coding-harness/fsd.md#67-provider-management-dedicated-early-milestone-m1), and the [glossary](../../GLOSSARY.md) are the maintained sources for requirements, behavior, and terminology.
- Follow [OpenAI's sign-in terms](https://openai.com/policies/sign-in-with-chatgpt-terms/), [sign-in contract](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), and [Responses preview restrictions](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations). Keep the [Go ownership](../../docs/adr/0001-own-the-go-harness.md) and [Tool Broker](../../docs/adr/0002-broker-all-tool-execution.md) boundaries intact.
- The [BUG-04 runbook](../../evals/bug-04/live-m0.md) describes the fixture, verifier, and attempt record. [M0 evidence](../../evals/bug-04/m0-evidence.md) is deterministic only; it does not establish account eligibility or live acceptance.
