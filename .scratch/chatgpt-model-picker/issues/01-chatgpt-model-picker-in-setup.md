# 01: Select a ChatGPT model from a live list during initial setup

**What to build:** When initial connection setup reaches model selection for a newly signed-in or remembered ChatGPT account, automatically load that account's live catalog and offer a visible keyboard picker instead of hidden Model ID entry. Deliver the complete success, loading, empty, error and cancellation paths through the existing shared application/provider capabilities and production TUI.

**Blocked by:** None (can start immediately).

**Status:** resolved — implemented and verified offline at the production-entrypoint executable PTY seam; standalone-artifact catalog validation and feature-wide acceptance are not claimed.

## Acceptance criteria

- [x] Both bare startup and explicit TUI setup reach the picker after successful explicit sign-in, remembered-account selection or the existing local connection suggestion. Local assessment remains request-free; opening a valid saved or explicit model route does not fetch a catalog.
- [x] Catalog discovery uses the intended account/endpoint and the existing shared provider-management capability. Reuse that policy for the later provider-screen ticket without adding a separate catalog implementation or bypassing account checks.
- [x] Loading is visible; Enter cannot select, complete or save while loading. Redraw, resize and cursor movement do not duplicate requests. No inference, capability probe, unsolicited browser launch or account rotation occurs.
- [x] Show sanitized listable model IDs and available display names. Up/Down moves a visible highlight, including beyond the viewport and after resize; Enter reviews exactly the highlighted ID, including a non-first entry. No manual ChatGPT Model ID input is offered.
- [x] Empty and failed discovery show safe feedback with Retry and Back. Retry starts one fresh request without overlap or automatic retries; no cached/configured/pinned substitution is presented as a live result.
- [x] Back returns to connection selection and cancels or invalidates discovery. Route/account changes invalidate pending results, selected models and reviewed completion actions; stale responses cannot replace the current draft. Recheck identity before accepting a result and completing the reviewed route.
- [x] Exit cancels and joins pending work before terminal restoration. Existing same-registration renewal may occur, but failure never silently activates another registration.
- [x] Selecting a model alone writes no default and creates no session/journal/writer/worktree. Complete setup remains explicit and saves the reviewed route before opening a session. Existing trusted/preserving save failures and resume behavior remain intact.
- [x] API-key/custom model entry and credentials remain unchanged. Catalog labels/errors cannot leak credential canaries or inject terminal control actions; listing is not advertised as capability verification.
- [x] Add and run production-executable PTY coverage with fake account/browser adapters and deterministic catalog responses for success, delayed loading, Retry/Back, empty/error, stale completion, account drift and terminal resize/exit. Independently inspect request counters, stores and session inventory.
- [x] Update old setup ChatGPT tests that expected hidden Model ID entry or no catalog after picker entry. Preserve zero-request assertions outside that boundary; record commands, revision/platform and coverage limits.

## Traceability

Source: PRD-0002, version 1.0; ADR 0026; M9.1 AC-02/03/04/06. Acceptance: setup portions of MC-01–MC-05 and MC-07, plus API-key/custom and saved-route regressions in MC-06. The existing production-PTY seam is proposed in the spec, not newly user-confirmed. Publication does not authorize live account activity, inference, release or milestone acceptance.

## Implementation and verification

Implementation commit: `3430e801d28ea1fa9290847cabfd11677e744705` on `feat/chatgpt-model-picker-01`.

[Evidence, commands, executable identity and limitations](../evidence/01-setup-picker.md). Full Go suite passed; focused race run passed; compiled production-entrypoint executable PTYs passed three repetitions on Darwin arm64. Fixtures independently check request provenance/counters, stores, session journals and resource inventory. The new catalog PTYs use the established test-executable production-entrypoint seam with fake outbound adapters, **not** a released/installed standalone binary. A standalone TLS-proxy experiment failed before discovery and is not acceptance evidence.

Shared discovery/picker machinery is available for ticket 02; `/provider` behavior is unchanged. No live calls, milestone acceptance, feature-wide MC acceptance, pilot or release status change is implied.
