# 07: Inspect the provider account and select a model route

**What to build:** Open `/provider` to see the active saved ChatGPT account and the current session's pinned model route. Deliberately select a valid route and model for a new session.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** resolved

Approved seams: production TUI through a deterministic PTY with isolated account/provider fixtures; shared saved-session route evidence. No real inference, account operations, or private eval data. Provider implementation/tests stay separate from parallel 08–10 work.

- [x] Distinguish the active ChatGPT account from the provider account pinned to the current session; display no credential secrets.
- [x] Start a new session with the selected route and verify its endpoint, provider account, and model are pinned in shared session evidence. Selecting a route does not rewrite an existing session.
- [x] A mismatched account on resume refuses before inference, with no automatic route/account rotation or fallback. Test against deterministic account/provider fixtures without real sign-in.

## Answer

Implemented `/provider` with local active-account vs shared pinned-route identity, no credential material or remote catalog requests. Explicit provider/endpoint and model entry acquires a new shared session; it never rewrites the original. The new invocation starts with per-edit approval, while failed selection/Esc preserves the original invocation and its authorization. Stale account selection and mismatched resume refuse without fallback or inference.

Five deterministic production-entrypoint PTY scenarios cover pinned route evidence, actual broker edit denial/bytes, old-grant preservation on refusal, account identity changes, idle guards, lease ownership, terminal restoration, and reopen. Repeated focused, race and relevant integration regressions pass. See [TDD and verification evidence](../07-provider-evidence.md). Ticket 08's in-progress account-action busy field must be added to provider guards when those independent branches are combined; the exact guard handoff is recorded in the evidence. No ATS/milestone or live acceptance changes.
