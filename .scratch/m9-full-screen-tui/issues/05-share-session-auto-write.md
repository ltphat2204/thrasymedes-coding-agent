# 05: Share explicit session auto-write across CLI and TUI

**What to build:** When starting a fresh session, explicitly opt into direct file editing by the main agent without per-edit prompts. Show the mode and completed diff in the TUI. The shared Tool Broker enforces the same scope in both presentations.

**Blocked by:** 04 — Resume a saved CLI or TUI session by ID.

**Status:** ready-for-agent

- [ ] Exercise both presentations under default and opt-in modes. An eligible direct edit in an opted-in session updates the file without a prompt and records an attributable checkpoint with durable start and completion. Evidence distinguishes the session authorization from individual human approval.
- [ ] Default mode still requires individual edit approval. Show the completed edit and identify the opt-in mode without calling it per-edit approval.
- [ ] Scope, staleness, writer leases and recovery rules continue to apply. Nested Code Mode edits, child-session edits, and restore keep their existing policies.
- [ ] Command admission and approval are unchanged; a denied command never starts and an unavailable command is not made available by auto-write. Commit and push remain separately proposal-bound.
- [ ] Reopen an opted-in session from either presentation. No action runs automatically and new edits do not inherit the opt-in.
