# PRD-0002 — Signed-in ChatGPT model picker

Status: implemented; integrated offline verification complete, independent two-axis review complete; review fix validated offline (see [review record](../../../.scratch/chatgpt-model-picker/evidence/04-review.md)); integration merge and milestone signoff remain separate

Version: 1.1 · Delivery: setup and provider picker integrated at `529c26d` · Test seam: user-confirmed production-entrypoint executable PTYs with fake outbound adapters; not standalone-release/live validation

[Integrated evidence and limits](../../../.scratch/chatgpt-model-picker/evidence/03-integrated-picker.md) · [MC-01–MC-07 offline outcomes](ats.md#integrated-offline-outcomes). Product scope is unchanged; this revision records delivery and verification, not milestone/release signoff.

## Problem Statement

A developer who has signed in to OpenAI reaches model selection but must remember and type a Model ID. The input deliberately hides typed characters, making it look unresponsive. The same manual-input problem exists after choosing ChatGPT in `/provider`. Signing in should let the developer discover and select models without knowing their IDs.

In the domain vocabulary, the signed-in OpenAI connection is **ChatGPT**, distinct from **OpenAI API** access using an API key. A live model catalog describes discoverable models, not verified tool compatibility. Credential persistence, a setup draft, a default model route and a session's pinned model route remain separate.

## Solution

Whenever initial connection setup reaches model selection for a remembered or newly signed-in ChatGPT account, automatically fetch that account's live model catalog and show a visible keyboard picker. Do the same after ChatGPT is selected in `/provider`. Up/Down moves the visible highlight; Enter selects the highlighted model for review. No manual Model ID input is offered in these ChatGPT flows.

Display loading, empty and failure states. Empty/failure states offer Retry and Back rather than hidden typing, cached substitutions or automatic retries. Back from initial setup returns to the connection menu; Back from the provider picker returns to provider route selection without changing the current session. API-key and custom-endpoint behavior remains unchanged.

Selection remains provisional. Initial Complete setup saves the reviewed default before opening a session. In `/provider`, Save as default and Open new session remain separate explicit actions.

## User Stories

1. As a developer, I want model choices after signing in to OpenAI, so that I do not need to know Model IDs.
2. As a returning developer, I want the remembered ChatGPT account's catalog loaded when setup reaches model selection, so that I do not repeat sign-in.
3. As a developer, I want the same picker after choosing ChatGPT in `/provider`, so that switching routes does not require manual model typing.
4. As a developer, I want a visible highlight, so that I know which model Enter will select.
5. As a keyboard user, I want Up/Down navigation, so that I can choose without a mouse.
6. As a developer, I want model IDs and available display names, so that similarly named choices remain distinguishable.
7. As a developer, I want the highlighted row to remain visible in a small terminal, so that navigation remains understandable.
8. As a developer, I want a loading indicator, so that a catalog request does not look like frozen input.
9. As a developer, I want Enter while loading to have no selection effect, so that no incomplete model choice is accepted.
10. As a developer, I want an explicit empty-list message, so that absence of models is not confused with loading.
11. As a developer, I want safe catalog failure feedback, so that I can recover without exposing credentials.
12. As a developer, I want Retry after an empty result or failure, so that I can request a fresh list.
13. As a developer, I want Back during discovery or after failure, so that I can choose another connection.
14. As a developer, I want no forced manual-ID fallback for ChatGPT, so that the original invisible-input problem does not return.
15. As a developer, I want catalog results bound to the selected account, so that I do not choose using another account's access.
16. As a developer, I want stale results discarded after changing accounts or leaving a picker, so that old responses cannot overwrite my new draft.
17. As a developer, I want credential repair to be explicit, so that listing failure does not silently launch a browser or rotate accounts.
18. As a developer, I want model selection to remain a draft, so that browsing does not save defaults or open a session.
19. As a developer, I want Complete setup to remain explicit, so that initial persistence and session creation are deliberate.
20. As a developer, I want Save as default independent of Open new session, so that changing future preferences does not repin my current session.
21. As a developer, I want abandoned selection to leave configuration and existing journals unchanged, so that browsing is reversible.
22. As an API-key user, I want existing model entry preserved, so that this change does not force catalog discovery on my route.
23. As a custom-endpoint user, I want explicit model IDs to remain usable, so that an unsupported catalog does not block my setup.
24. As a developer, I want listing distinguished from inference and capability probing, so that choosing a listed model does not imply tool support or spend inference capacity.
25. As a developer, I want a valid saved or explicit model route to open as before, so that normal startup does not introduce unnecessary discovery.
26. As a developer, I want cancellation, exit and terminal resize to remain reliable, so that pending discovery cannot trap or corrupt the terminal.
27. As a developer, I want secrets and terminal control sequences excluded from catalog presentation, so that provider responses cannot compromise my terminal or logs.
28. As a developer, I want existing edit and Git approval rules preserved, so that changing models conveys no additional authority.

## Implementation Decisions

- Reuse the existing shared provider-management catalog capability and provider adapter; keep network/credential behavior outside presentation. Both setup and provider selection use the same account-scoped discovery policy rather than separate catalog implementations.
- Apply only to the signed-in ChatGPT route. Direct OpenAI API and trusted custom endpoints retain their current entry, credential and review contracts. No CLI catalog or configuration schema change is required.
- Start one asynchronous catalog operation on entering ChatGPT model selection: after successful explicit login, after choosing a remembered ChatGPT route, or after setup's existing local connection suggestion. Loading is visible. Merely opening `/provider`, highlighting a route, inspecting an existing pin, or opening a valid saved/explicit route does not fetch a catalog.
- This is a narrow exception to the earlier startup no-automatic-provider-request rule. Local assessment remains local; entering the ChatGPT picker permits discovery only, including existing same-registration renewal when needed. No probe, inference, browser launch, account rotation or default publication follows from discovery.
- Bind each request/result to its intended endpoint/account and picker generation. Recheck identity before accepting results and again before committing a reviewed route. Never silently activate another account to make a request succeed. Invalidate model selection and reviewed save/open actions when their account or route changes.
- Represent idle/loading/list/empty/error/review states explicitly enough to prevent duplicate submissions and stale completion. Do not request on redraw, resize or cursor movement. Retry starts one fresh request; do not overlap retries or retry automatically.
- Show sanitized IDs and available display names from the live listable catalog. Do not insert cached/configured/pinned models into a failed or empty live result. The selected ID, not its display name, goes through existing local route review.
- Up/Down keeps the highlight visible; Enter reviews a listed choice without also completing setup or saving/opening a session. Preserve existing explicit completion and provider-action keys. Lists larger than the viewport and terminal resizing remain usable; search, mouse support and new picker preferences are not required.
- Back cancels or invalidates pending discovery and returns to route selection. Exit cancels and joins work before terminal restoration. Late results cannot restore a dismissed picker. Keep existing active-turn/account/save/open/authorization exclusion rules.
- Empty/error screens expose Retry and Back. Provider errors are safely summarized without raw OAuth payloads, access tokens, refresh tokens or accidental input echoes. No generic raw-echo change is part of this feature.
- Existing default publication, current-session preservation, resume pins, writer leases and Tool Broker authority remain unchanged.

## Testing Decisions

- Prefer one primary seam: the production executable through real PTYs, with the existing deterministic provider transport and fake account/browser adapters. Assert visible behavior and independently inspect configuration, journals, account identities and request counters rather than internal view fields.
- Exercise bare startup and explicit TUI setup, successful login, remembered-account suggestion/selection and `/provider` ChatGPT selection. Serve multiple listable models plus hidden records; select a non-first entry with arrow keys and verify the exact reviewed/persisted/new-session model ID.
- Prove loading and Enter suppression with a controlled delayed response; cover empty/error, explicit Retry, Back, cancellation/exit, account drift, late completion, long lists, resize and safe rendering. Use credential/control-sequence canaries and verify output and persisted artifacts.
- Prove no inference/probe, no catalog on mere provider-view opening or valid saved-route startup, no duplicate fetch on redraw/navigation, and no session/default effects before explicit completion. Test each request uses the intended registration.
- Reuse startup ChatGPT remembered-connection PTYs, provider active-versus-pinned-account tests, provider independent-action PTYs and existing catalog filtering/freshness tests as prior art. Update old ChatGPT assertions that expected Model ID input or zero requests after entering model selection; preserve zero-request assertions outside that boundary.
- Retain API-key/custom input regressions and existing save/open/resume/approval tests. Add a focused adapter test only if a request-identity race cannot be deterministically exercised at the PTY seam.
- The user explicitly confirmed the existing production-entrypoint PTY seam for implementation and integrated verification. The compiled test executable uses fake outbound adapters; do not conflate that evidence with standalone release catalog validation. Specification publication itself remains distinct from the newly recorded test runs.

## Out of Scope

API-key/custom model pickers; replacing `/provider` route entry itself; changing their input echo policy; fuzzy search; catalog caching; manual ChatGPT model-ID fallback; automatic model choice, fallback or account rotation; capability probes; inference; new credential storage; changing configuration schemas or tool permissions; live validation, release publication or pilot signoff.

## Further Notes

The user approved automatic loading, Retry/Back without manual fallback, and scope extending to `/provider` only for signed-in OpenAI. This document synthesizes those decisions; it authorizes neither implementation nor real account activity by itself.

Sources: [conversation working record](../../../.scratch/chatgpt-model-picker/spec.md), [glossary](../../../GLOSSARY.md), [existing startup specification](../../../.scratch/tui-startup-onboarding/spec.md), [provider/startup FSD](../0001-go-coding-harness/fsd.md#74-tui-startup-and-saved-default-routes), [ADR 0025](../../adr/0025-separate-tui-setup-defaults-from-session-authority.md), [discovery exception ADR](../../adr/0026-load-chatgpt-catalog-on-model-selection.md), [M9.1 milestone](../../milestones/0013-tui-startup-and-saved-default-routes.md), [acceptance scenarios](ats.md).
