# 02: Select a ChatGPT model from a live list in the provider screen

**What to build:** After a developer chooses the signed-in ChatGPT connection in the idle provider screen, automatically load its account-scoped live model list and use the setup picker behavior. Keep browsing, selecting, saving defaults and opening a new session separate.

**Blocked by:** 01 — Select a ChatGPT model from a live list during initial setup.

**Status:** ready-for-agent

## Acceptance criteria

- [ ] Merely opening the provider screen, viewing the current pin or highlighting a route performs no catalog request. Selecting ChatGPT enters model selection and automatically loads the catalog for the intended registration, independently of the current session's pinned account.
- [ ] Reuse the shared discovery policy and picker behavior delivered by ticket 01. Up/Down/Enter, display names/IDs, long-list scrolling, resize, loading, submission suppression, empty/error and Retry/Back behave consistently across both surfaces.
- [ ] Back returns to provider route selection without changing the current session. Leaving the screen, changing route/account or exiting cancels or invalidates discovery; stale results cannot restore an old picker or reviewed save/open action.
- [ ] Account drift fails closed before accepting catalog results and before save/open; no silent account activation, provider fallback, browser launch, inference or capability probe occurs.
- [ ] Enter reviews the highlighted model only. Save as default neither opens nor repins a session; Open new session does not save defaults. Both retain existing idle/exclusion rules, trusted publication behavior and fresh-session authorization boundaries.
- [ ] Failed discovery/review/save/open preserves the current session and its journal/pin. Abandoning selection changes neither defaults nor session identity.
- [ ] API-key/custom route and model entry retain their existing behavior. Replacing provider route text entry itself or enabling generic raw input echo is not part of this ticket.
- [ ] Add and run production-executable PTYs using deterministic catalogs and isolated registrations. Verify a non-first selected model, exact request provenance, Retry/Back, stale completion/account drift, independent save/open effects and output/artifact redaction with independent store/journal/counter checks.
- [ ] Update old provider ChatGPT tests that expected manual model input or zero requests after ChatGPT picker entry; keep no-network-on-view-opening and API-key/custom assertions. Run relevant setup regressions to catch divergence, and record commands, revision/platform and evidence limits.

## Traceability

Source: PRD-0002, version 1.0; ADR 0026; M9.1 AC-02/05/06. Acceptance: provider portions of MC-01–MC-07, alongside the setup behavior delivered by ticket 01. Follow the proposed existing production-PTY seam. No live account activity, inference, release or milestone acceptance is authorized.
