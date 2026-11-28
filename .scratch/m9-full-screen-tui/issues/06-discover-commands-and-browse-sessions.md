# 06: Discover slash commands and browse saved sessions

**What to build:** Use `/help` in the composer to discover available local commands and `/sessions` to select a saved session. Keep secondary screens off the default transcript.

**Blocked by:** 04 — Resume a saved CLI or TUI session by ID.

**Status:** ready-for-agent

- [ ] `/help` lists available commands; unknown slash commands show a local error without submitting a model turn. Ordinary prompts still reach the model.
- [ ] `/sessions` uses a bounded application query and lets the developer reopen a chosen non-latest session, showing its identity and saved workspace/route without submitting a turn or resolving a gate.
- [ ] `Esc` closes the secondary view and returns to the transcript. Opening a view grants no new authority and does not parse the journal in presentation.
