# M9.1 — TUI startup and saved default routes

**Status:** In progress; merger review pending · **Revision:** 1.4 · **Evidence:** [Integrated offline verification](../spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes)

[Working specification](../../.scratch/tui-startup-onboarding/spec.md) · [PRD PR-10](../spec/0001-go-coding-harness/prd.md) · [SRS SR-11](../spec/0001-go-coding-harness/srs.md#sr-11) · [FSD §7.4](../spec/0001-go-coding-harness/fsd.md#74-tui-startup-and-saved-default-routes) · [ATS acceptance](../spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes) · [ADR 0025](../adr/0025-separate-tui-setup-defaults-from-session-authority.md)

## Scope

- Make zero-argument `thras` and explicit `thras tui` use one fresh-session startup/setup flow while retaining help, non-TUI CLI and non-TTY contracts.
- Preserve explicit invocation and saved-route precedence. Before session creation, suggest a connection for the setup draft only when there is no saved default; otherwise a broken saved default opens the route menu without fallback. Assess local prerequisites without provider requests; entering signed-in ChatGPT model selection permits automatic account-scoped catalog discovery under [ADR 0026](../adr/0026-load-chatgpt-catalog-on-model-selection.md).
- Reuse persisted ChatGPT sign-in; keep API/custom secrets environment-derived. Complete initial setup saves the chosen default; later saving defaults and opening new sessions are separate actions.
- Save through shared trusted, preserving, conflict-aware configuration capabilities; keep pinned routes, account identity, session ownership, resume/recovery and all Tool Broker authorization boundaries intact.
- Document user-facing behavior and gather deterministic production-entrypoint evidence; no live inference is required.

## Observable acceptance criteria

No criterion is marked passed at milestone level. [Ticket 07](../../.scratch/tui-startup-onboarding/issues/07-verify-integrated-startup-and-update-guidance.md#offline-reconciliation-for-the-merger) reconciles the integrated offline matrix and coverage limits across all six criteria; it includes temporary production binaries, fake account/browser adapters, independent store and process checks, and separate authorization regressions. The [ATS section](../spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes) contains the scenario details and requirement mapping. [Ticket 08](../../.scratch/tui-startup-onboarding/issues/08-release-setup-route-input-unresponsive.md) revises AC-02–04; ticket 07 is historical evidence and does not establish the revised scenarios.

- **M9.1-AC-01 — Entry and compatibility:** real PTYs prove both entrypoints; non-TTY subprocesses fail without effects; help/subcommands and CLI JSON/JSONL remain compatible.
- **M9.1-AC-02 — Setup before session:** with no saved default, a locally usable active ChatGPT connection, configured OpenAI API access, or a single usable trusted custom endpoint (in that order) suggests a draft connection and goes directly to model selection. Esc opens the Up/Down route menu. Multiple usable custom endpoints without a higher preference, no ready connection, or a broken saved default show the menu, with separate configured trusted endpoint entries and no silent provider switch. Setup keeps the composer disabled and creates no journal/session/writer/worktree or automatic browser/probe/inference request; only entry into the ChatGPT picker permits catalog discovery.
- **M9.1-AC-03 — Account lifecycle:** verify with fake adapters that Enter on the labeled ChatGPT browser sign-in entry explicitly starts the existing flow; showing or highlighting the entry does not. First sign-in establishes the active account; successful login advances to model selection, not a default save. Verify remembered access/restart, cancel/error/drain/exit, provider-specific API guidance and redaction.
- **M9.1-AC-04 — Durable defaults:** after model selection, explicit Complete setup saves before session open; restart reuses the exact route, and later sign-ins do not rewrite the binding. Independent before/after reads prove preserving writes, atomic no-clobber creation, serialization of cooperating Thras saves, change detection through the final version check and fail-closed trust/permission/publication errors. Only writers ignoring the lock can race existing-file replacement between the final check and rename. Failed saves stay setup; a later session-open failure does not erase a successful save.
- **M9.1-AC-05 — Independent route actions:** explicit invocation flags are not persisted; later Save as default neither opens nor repins a session, and Open new session does not save. Account/default drift never silently substitutes another identity.
- **M9.1-AC-06 — Resume, errors and authority:** shared pin/lease/recovery and direct/nested/child/command/Git approval regressions remain intact. No automatic fallback, prompt retry or inferred editing authorization follows setup or repair. Remote rejection is not treated as a remotely verified connection.

## Signed-in ChatGPT model-picker follow-up

[PRD-0002](../spec/0002-chatgpt-model-picker/prd.md) · [Tracker spec](../../.scratch/chatgpt-model-picker/spec.md) · [ADR 0026](../adr/0026-load-chatgpt-catalog-on-model-selection.md) · [MC-01–MC-07 acceptance](../spec/0002-chatgpt-model-picker/ats.md).

Specified, implementation and evidence pending. This extends AC-02–06: initial setup and `/provider` after ChatGPT route selection automatically show an account-scoped live model list; Up/Down/Enter visibly selects, loading is explicit, and empty/error offers Retry/Back without manual ID fallback. Stale account/route responses are rejected; exiting or choosing a model alone does not save/open/repin. API-key/custom behavior and separate completion/save/open actions remain unchanged. Observable evidence must satisfy MC-01–MC-07 through the proposed existing production-PTY seam. Historical evidence does not establish this revised scope.

## Delivery and evidence boundaries

This is a planned follow-up to the implemented alpha TUI, not a reopening or retroactive pass of [M9](0011-full-screen-tui.md). Preserve M9's maintainer waiver, historical evidence, unpassed live criteria and the ordinary [pilot](0010-developer-pilot.md) entry rules. M9.1's deterministic startup scenarios do not substitute for a real end-to-end TUI task. No live account action, inference, new release or pilot invitation is authorized by approval of this specification.

Use the user-confirmed production-PTY seam with fake account/browser adapters and deterministic provider responses. Inspect actual stores/journal inventory and request counters, not only UI messages; use focused adapter tests for filesystem races that cannot be driven reliably from a PTY. Record executable/revision/platform and what was actually run when implementation evidence becomes available.
