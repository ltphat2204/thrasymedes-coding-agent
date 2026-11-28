# 09: Inspect context, traces, and child sessions on demand

**What to build:** Open `/context`, `/trace`, and `/agents` from the transcript for the selected session's context usage, active skills and MCP resources, tool trace detail, and active child session status.

**Blocked by:** 06 — Discover slash commands and browse saved sessions.

**Status:** resolved

- [x] Show context use and active skill/MCP information for the selected session, with unavailable or unknown data labeled rather than inferred.
- [x] Open a tool or Code Mode trace by its reference and inspect bounded detail; loading or paging a view does not pull unbounded raw output into the TUI.
- [x] Show child-session identity and status from the shared app, distinguishing recorded outcomes from active or unknown work.
- [x] Check empty and populated views through the TUI with deterministic fixtures. The views remain read-only, never parse journals in presentation, and return to the transcript with `Esc`.

## Answer

Implemented isolated inspection commands/views and shared bounded context, trace and child projections. Context/trace serialize with turns under the held session lock; child inspection uses capped read-only prefix snapshots and distinguishes active controllers, recorded terminal outcomes and unknown evidence. No task, grant, journal append or provider/account action is created by opening/paging a view. Uses ticket 06 local-command/view hooks; only additive command registration and `/trace REFERENCE` dispatch touch the common dispatch file.

Production deterministic PTYs cover empty/populated views, exact referenced direct/Code Mode paging, context usage, recorded child identity, terminal escaping and Esc. Shared queries prove held ownership/read-only history, selected skill, UTF-8/page/cursor bounds, real active children -> recorded completion, unreadable evidence and oversized-load refusal. Targeted tests, race gates and architecture guards pass. [Evidence, commands and limitations](../09-inspection-evidence.md). Full integration suite and intended-build/live acceptance remain later work.
