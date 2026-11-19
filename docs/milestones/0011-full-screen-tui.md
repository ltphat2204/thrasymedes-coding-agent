# M9 — Required full-screen TUI

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui)

## Scope

- Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, provider routes/accounts, context meter, code traces, active child coding tasks, workflow/ticket status.

## Acceptance criteria

- CLI and TUI behave identically for permissions/session semantics. TUI is **required**, not optional. Run TUI task-usability checks with the existing Level 2 pilot protocol, not a new evaluation level.
