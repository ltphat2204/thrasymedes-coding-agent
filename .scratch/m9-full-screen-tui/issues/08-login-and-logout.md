# 08: Sign in and out of ChatGPT from the TUI

**What to build:** Use `/login` for the existing ChatGPT browser sign-in flow and `/logout` to disconnect the active account after confirmation. Both commands use existing application account management, without entering credentials in chat.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** ready-for-agent

- [ ] `/login` invokes the established browser flow, reports waiting and outcome, and handles cancellation/error without exposing secrets or submitting chat text.
- [ ] `/logout` shows which active account would be disconnected and requires confirmation. Cancellation has no effect. Report local disconnection separately from confirmed server revocation.
- [ ] Refuse account changes while a turn is active. Neither command rewrites a pinned session route or triggers automatic fallback.
- [ ] Verify success, refusal, error, and cancellation using deterministic account/browser adapters; no live account change is required to complete this ticket.
