# 07: Inspect the provider account and select a model route

**What to build:** Open `/provider` to see the active saved ChatGPT account and the current session's pinned model route. Deliberately select a valid route and model for a new session.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** claimed

Approved seams: production TUI through a deterministic PTY with isolated account/provider fixtures; shared saved-session route evidence. No real inference, account operations, or private eval data. Provider implementation/tests stay separate from parallel 08–10 work.

- [ ] Distinguish the active ChatGPT account from the provider account pinned to the current session; display no credential secrets.
- [ ] Start a new session with the selected route and verify its endpoint, provider account, and model are pinned in shared session evidence. Selecting a route does not rewrite an existing session.
- [ ] A mismatched account on resume refuses before inference, with no automatic route/account rotation or fallback. Test against deterministic account/provider fixtures without real sign-in.
