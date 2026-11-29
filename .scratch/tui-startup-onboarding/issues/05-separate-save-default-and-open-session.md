# 05: Separate Save as default from Open new session

**What to build:** In the provider view, deliberately save a default for future invocations or open a new session without changing defaults. Both actions support the completed API, ChatGPT and trusted custom-route flows while preserving the current session's pinned identity.

**Blocked by:** 03 — Sign in to ChatGPT during setup and remember the connection; 04 — Complete setup for a trusted custom endpoint.

**Status:** claimed — feat/tui-startup-05

**Traceability:** M9.1-AC-04/05/06; START-04/05/06; user stories 20, 24–30, 38–39.

- [ ] Production PTYs expose clearly distinct Save as default and Open new session actions. Opening a selected route never implicitly saves it; saving a default neither opens a session nor repins the current one. Login alone remains independent of both.
- [ ] For API, ChatGPT and trusted custom choices, verify the saved future default and current pin independently. Restart uses the deliberate default; a changed active ChatGPT identity is not silently substituted for the selected account.
- [ ] Explicit invocation flags remain temporary and do not become defaults through startup or route switching. Ordinary non-overridden CLI resolution sees intentional shared default saves without changing CLI implicit-route and JSON/JSONL contracts.
- [ ] Later saves use the shared preserving, expected-version publication. Permission/trust/conflict/publication failure preserves the current controller/session and prior valid configuration, produces no false success and does not automatically retry or open a new session.
- [ ] Enforce idle-only actions and pending turn/account/cancellation-drain/save/session-transition/authorization interlocks. Repeated or queued key input cannot cause duplicate save/open effects or act on a stale selection; retain ownership and joined cleanup of existing session transitions.
- [ ] Verify no transfer or persistence of auto-write, per-edit consent, commands or Git proposals when saving/opening. Default per-edit approval and protected nested/child/restore boundaries stay intact; saving does not advance a human gate.
