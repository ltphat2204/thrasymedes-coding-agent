# 08: Sign in and out of ChatGPT from the TUI

**What to build:** Use `/login` for the existing ChatGPT browser sign-in flow and `/logout` to disconnect the active account after confirmation. Both commands use existing application account management, without entering credentials in chat.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** resolved

Claimed in `/tmp/thras-m9-08` on `m9/08-accounts`. Approved test seams: production TUI entrypoint through a PTY with deterministic account/browser adapters injected at existing provider management, plus a real credential-lock forced identity-swap test; no live account operations or inference.

- [x] `/login` invokes the established browser flow, reports waiting and outcome, and handles cancellation/error without exposing secrets or submitting chat text.
- [x] `/logout` shows which active account would be disconnected and requires confirmation. Cancellation has no effect. Report local disconnection separately from confirmed server revocation.
- [x] Refuse account changes while a turn is active. Neither command rewrites a pinned session route or triggers automatic fallback.
- [x] Verify success, refusal, error, and cancellation using deterministic account/browser adapters; no live account change is required to complete this ticket.

## Answer

Implemented asynchronous account actions through the existing management/browser flow. Logout confirmation binds the reviewed identity under the production credential flock before any revocation or local mutation; CLI empty-expected behavior is unchanged. Cancellation remains busy until the adapter drains, including joined exit. Production-entrypoint PTYs demonstrate success, refusal, error, Enter/n/Esc consent safety, active-turn refusal, secret suppression and unchanged session journals/routes. Forced identity swap after the UI precheck is refused by the real account adapter with no remote effects.

[Evidence, recovered red traces, passing three-repeat account race and targeted credential/CLI race, boundary/vet gates, integration handoff and limits](../08-accounts-evidence.md). Full combined integration regression and live M9 acceptance are not claimed.

## Comments

- 2026-11-29: Recovered previous agent's uncommitted changes without resetting them. Reproduced and fixed the unfinished account-drain exit-status tracer; retained the original security regression red trace and fresh verification logs.
