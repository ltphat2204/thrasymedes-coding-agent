# 09: Inspect context, traces, and child sessions on demand

**What to build:** Open `/context`, `/trace`, and `/agents` from the transcript for the selected session's context usage, active skills and MCP resources, tool trace detail, and active child session status.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** ready-for-agent

- [ ] Show context use and active skill/MCP information for the selected session, with unavailable or unknown data labeled rather than inferred.
- [ ] Open a tool or Code Mode trace by its reference and inspect bounded detail; loading or paging a view does not pull unbounded raw output into the TUI.
- [ ] Show child-session identity and status from the shared app, distinguishing recorded outcomes from active or unknown work.
- [ ] Check empty and populated views through the TUI with deterministic fixtures. The views remain read-only, never parse journals in presentation, and return to the transcript with `Esc`.
