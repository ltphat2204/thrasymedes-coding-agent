# 02: Select a ChatGPT model from a live list in the provider screen

**What to build:** After a developer chooses the signed-in ChatGPT connection in the idle provider screen, automatically load its account-scoped live model list and use the setup picker behavior. Keep browsing, selecting, saving defaults and opening a new session separate.

**Blocked by:** 01 — Select a ChatGPT model from a live list during initial setup.

**Status:** resolved — implemented and verified offline at the production-entrypoint executable PTY seam; standalone-artifact catalog validation and feature-wide acceptance are not claimed.

## Acceptance criteria

- [x] Merely opening the provider screen, viewing the current pin or highlighting a route performs no catalog request. Selecting ChatGPT enters model selection and automatically loads the catalog for the intended registration, independently of the current session's pinned account.
- [x] Reuse the shared discovery policy and picker behavior delivered by ticket 01. Up/Down/Enter, display names/IDs, long-list scrolling, resize, loading, submission suppression, empty/error and Retry/Back behave consistently across both surfaces.
- [x] Back returns to provider route selection without changing the current session. Leaving the screen, changing route/account or exiting cancels or invalidates discovery; stale results cannot restore an old picker or reviewed save/open action.
- [x] Account drift fails closed before accepting catalog results and before save/open; no silent account activation, provider fallback, browser launch, inference or capability probe occurs.
- [x] Enter reviews the highlighted model only. Save as default neither opens nor repins a session; Open new session does not save defaults. Both retain existing idle/exclusion rules, trusted publication behavior and fresh-session authorization boundaries.
- [x] Failed discovery/review/save/open preserves the current session and its journal/pin. Abandoning selection changes neither defaults nor session identity.
- [x] API-key/custom route and model entry retain their existing behavior. Replacing provider route text entry itself or enabling generic raw input echo is not part of this ticket.
- [x] Add and run production-executable PTYs using deterministic catalogs and isolated registrations. Verify a non-first selected model, exact request provenance, Retry/Back, stale completion/account drift, independent save/open effects and output/artifact redaction with independent store/journal/counter checks.
- [x] Update old provider ChatGPT tests that expected manual model input or zero requests after ChatGPT picker entry; keep no-network-on-view-opening and API-key/custom assertions. Run relevant setup regressions to catch divergence, and record commands, revision/platform and evidence limits.

## Traceability

Source: PRD-0002, version 1.0; ADR 0026; M9.1 AC-02/05/06. Acceptance: provider portions of MC-01–MC-07, alongside the setup behavior delivered by ticket 01. Follow the proposed existing production-PTY seam. No live account activity, inference, release or milestone acceptance is authorized.

## Implementation and verification

Implementation: `6f4bd5946666a04069851531fad4c91675f5bce3` on `feat/chatgpt-model-picker-02`, based on integration `daf2645499f5bd0776a26c94190f21e88e05f6a9`.

[Evidence, commands, executable identity and limitations](../evidence/02-provider-picker.md). Full Go suite, focused provider/setup race run and compiled production-entrypoint executable PTYs (three repetitions) passed on Darwin arm64. Tests independently check request provenance/counters, account identities, defaults and session journals. Shared picker navigation/rendering and asynchronous discovery lifecycle now serve both setup and provider.

The user explicitly requested the production PTY seam for this task. New catalog evidence uses a test executable invoking production code with fake outbound adapters, **not** a released/installed standalone artifact. No live calls, release, milestone or feature-wide MC acceptance is implied; ticket 03 remains pending.
