# 10: Review workflow status and resolve an exact commit gate

**What to build:** Open `/workflow` to inspect workflow decisions and ticket status, then inspect and explicitly resolve a pending commit gate using the same shared Git proposal validation as the CLI.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** ready-for-agent

- [ ] Show the workflow/profile explanation, ticket status, and pending gate for the selected work. Opening the view or resuming a session does not advance a gate.
- [ ] Present the specific commit proposal for review before accepting a decision. A denial or stale, mismatched, expired, or cross-action decision does not mutate Git HEAD or index.
- [ ] In a disposable Git fixture, the exact reviewed approval commits only attributable reviewed changes, preserves unrelated work, and advances only that gate. A prior edit approval does not count as a commit approval.
- [ ] Push remains in the CLI behind its distinct reviewed proposal; the TUI view cannot authorize it implicitly.
