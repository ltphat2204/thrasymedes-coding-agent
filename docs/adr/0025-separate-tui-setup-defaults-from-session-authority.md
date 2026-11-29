# Separate TUI setup and saved defaults from session authority

**Status:** Accepted · **Implementation:** In progress; direct API setup verified offline

Bare `thras` and `thras tui` will share a pre-session setup surface: an explicit saved default or invocation route must satisfy local prerequisites before a fresh session opens. This replaces the TUI's implicit API-key/model fallback, not the existing line-oriented CLI contract. Missing credentials must not prevent reaching setup, and a locally ready route must not be described as remotely verified.

Credential persistence, default model route persistence and a session's pinned route are independent. ChatGPT keeps its existing private credential lifecycle; API/custom secrets remain environment-derived. Completing initial setup saves the explicit route; later Save as default and Open new session are separate actions. Shared application capabilities own trusted, preserving, conflict-aware default writes, not presentation code. A default binds the intended provider account rather than silently following another active identity. It never repins a session, authorizes tools or transfers auto-write. Resume remains a pinned-session path and fails rather than substituting a new session or provider.

We choose explicit setup/default consent over remembering the last-used route or probing providers at startup: those alternatives can silently change billing/disclosure identities or cause network activity. This keeps startup usable without weakening the shared application/Tool Broker boundaries in [ADR 0023](0023-share-the-application-and-tool-broker-between-presentations.md) and [ADR 0024](0024-scope-session-auto-write-to-direct-edits.md).

For default publication, serialize cooperating Thras saves with a lock held through publication and detect existing-file changes through the final version check. Atomic replacement is not compare-and-swap: only writers ignoring the lock can race between the final check and rename. Missing-file publication retains an atomic no-replace guarantee, even against writers ignoring the lock. Trust checks and explicit reload/reselection on conflict still apply.

Traceability: [working specification](../../.scratch/tui-startup-onboarding/spec.md), [PRD PR-10](../spec/0001-go-coding-harness/prd.md), [FSD §7.4](../spec/0001-go-coding-harness/fsd.md#74-tui-startup-and-saved-default-routes), [M9.1 milestone](../milestones/0013-tui-startup-and-saved-default-routes.md). This decision does not upgrade historical M9 evidence, authorize live inference or publish a release.
