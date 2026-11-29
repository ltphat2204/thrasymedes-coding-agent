# M9 — Full-screen TUI

Status: resolved

Revision: 1.2 · Implementation: tickets 01–10 resolved offline; 11–12 resolved administratively by maintainer-requested **WAIVER / deferred live gate** for `v0.1.0-alpha.1`. M9 live acceptance is not demonstrated; M9-AC-01/02 remain unpassed/pending validation.

## Release disposition

The user explicitly requested closing the remaining tickets, delivering main, a tool-focused README and an alpha release. This is an administrative release exception with validation debt, **not** a test pass or completion of live acceptance. The original requirements and testing decisions below remain the validation target. Historical blocked preflight evidence is preserved as history, not an active unresolved ticket.

[Updated authorization handoff](12-acceptance-handoff.md): live profile/isolation confirmation is still missing, and any future live executable/case/profile/attempt needs separate bounded authorization. Revalidate the exact intended build/trust profile before acceptance; old candidate evidence does not certify a new release binary. No live run, account action or pilot invitation is authorized. See the synchronized [milestone](../../docs/milestones/0011-full-screen-tui.md#administrative-closure-and-release-exception) and [ATS](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui). No architecture or runtime permission change is made.

## Problem Statement

A developer can complete coding tasks in the line-oriented CLI, but streaming output, diff review, approvals, and session inspection compete for the same terminal. The developer needs a full-screen interface that keeps the conversation central, reduces routine edit prompts when explicitly requested, and preserves the same Tool Broker and recovery guarantees. Maintainers need to verify this on the intended macOS build before opening the developer pilot.

## Solution

Add `thras tui` as a transcript-first interface with a composer and a compact status line. Show reviews and approvals in context; use slash commands to open secondary screens and manage ChatGPT sign-in. Provide a shared, explicitly selected auto-write mode for direct edits by the main agent. The default still requires per-edit approval. Commands and Git proposals keep their existing authorization boundaries.

## User Stories

1. As a developer, I want to open a full-screen TUI explicitly, so that existing CLI and scripted workflows stay unchanged.
2. As a developer, I want a clear error without a TTY, so that I can choose the line-oriented CLI instead.
3. As a developer, I want a transcript, composer, and compact status line, so that I can focus on the turn without a permanent dashboard.
4. As a developer, I want streaming model and tool progress, so that I can tell what the agent is doing.
5. As a developer, I want to scroll back while a turn streams and resize without restarting it, so that I can inspect earlier output.
6. As a developer, I want to review the pending diff before approving an edit in the default mode, so that I can decide on the exact change.
7. As a developer, I want a long review to be navigable or explicitly blocked, so that I cannot approve content I cannot inspect.
8. As a developer, I want `y` to approve and `n` to deny a pending command, so that I can decide without a separate dialog.
9. As a developer, I want `Tab` to enter an optional reason, so that I can explain a decision without typing into the model transcript or accidentally pressing `y` or `n`.
10. As a developer, I want Deny to leave the reviewed action unexecuted, so that declining is safe.
11. As a developer, I want to opt into auto-write when starting a session, so that the main agent can make routine direct edits without interrupting me.
12. As a developer, I want to see what auto-write changed and what mode is active, so that I retain visibility even without per-edit prompts.
13. As a developer, I want CLI and TUI to enforce the same auto-write scope, so that changing interface cannot broaden authority.
14. As a developer, I want shell and project-check execution to keep their existing gates, so that auto-write does not imply permission to run commands.
15. As a developer, I want a separately reviewed Git proposal for commit or push, so that editing or approving a command cannot authorize repository publication.
16. As a developer, I want Stop to cancel the active turn without closing the TUI, so that I can inspect the outcome.
17. As a developer, I want to see when cancellation is still in progress, so that I do not mistake a request for completed cleanup.
18. As a developer, I want to start a session or reopen one by ID, so that I can move between the CLI and TUI without losing its identity.
19. As a developer, I want to browse a bounded session list, so that I can select a session other than the latest without memorizing its ID.
20. As a developer, I want a busy-session warning instead of a second controller, so that two presentations cannot race on the same session.
21. As a developer, I want recovery to distinguish recorded completion from an unknown tool outcome, so that reopening cannot silently replay a change.
22. As a developer, I want `/help` and slash commands for secondary screens, so that I can discover them without leaving the transcript by default.
23. As a developer, I want `/provider` to show the active ChatGPT account and let me select a model route for a new session, so that I know which service and model will run.
24. As a developer, I want resumed sessions to show their pinned model route and refuse a mismatched account, so that they cannot silently use a different identity.
25. As a developer, I want `/login` to open the existing browser sign-in flow, so that credentials are not entered in chat.
26. As a developer, I want `/logout` to identify the active account and distinguish local disconnection from confirmed server revocation, so that I know what happened.
27. As a developer, I want to inspect context usage, tool traces, active child sessions, and workflow or ticket status on demand, so that they do not clutter the transcript.
28. As a developer, I want to review and resolve a pending commit gate from the workflow screen, so that I do not have to switch interfaces to make the decision.
29. As a maintainer, I want independent workspace and Git evidence from the intended macOS build, so that internal TUI acceptance does not rely on what the screen claims.
30. As a maintainer, I want offline development and live acceptance to be separate, so that coding work does not implicitly authorize inference or a developer pilot.
31. As a developer, I want to see the active skill and MCP resource information on demand, so that I can understand what informs the current session.

## Implementation Decisions

- Start with a macOS Bubble Tea spike. Keep the toolkit only if the transcript layout, keyboard input, scrolling, streaming, resize, and terminal restoration work; otherwise document the failing behavior and evaluate an equivalent. Keep toolkit use in presentation.
- Build on the existing shared application session-open, turn, resume, typed event observer, approval callback, provider management, and workflow/Git operations. The TUI runs the turn outside its UI loop and uses a bounded presentation bridge. Transient deltas may coalesce; decisions and terminal outcomes must not disappear. No second agent loop, event bus, journal reader, or authorization engine. Add narrow shared read projections only where existing APIs cannot supply bounded views.
- Render untrusted output as text. Bind each pending approval to its exact reviewed action. Enter in the composer does not approve; `y`/`n` choose only while the matching request is focused. `Tab` focuses the optional reason; while editing it, those letters are ordinary input. No `other` decision. A reason does not grant authority or go into the chat composer. If the full review cannot be made inspectable, provide no approval. A stale, canceled, or mismatched response must not execute an action.
- Auto-write is an invocation opt-in when starting a fresh session, common to CLI and TUI, not a saved default or inherited on resume. It authorizes only otherwise-valid direct brokered file edits by the main agent in the granted workspace. It retains scope, staleness, writer lease, checkpoint, attribution, and durable start/result rules. Show completed changes after the effect. Code Mode nested edits, child-session edits, and restore operations keep their existing approval rules. Check and shell admission rules are unchanged; an approval is not a means of enabling prohibited commands.
- Stop cancels the active turn via the shared lifecycle. Display stopping until core reports a terminal outcome. Request cancellation before leaving during an active turn. Resume a saved session under its existing lease and pinned model route; refuse incompatible state rather than taking over. Start with ID-based navigation, then add the bounded session list. Reopening by itself neither runs a turn nor resolves a human gate.
- Use local slash commands `/help`, `/sessions`, `/provider`, `/context`, `/trace`, `/agents`, `/workflow`, `/login`, and `/logout`. Include active skills and MCP information in the context view. Unknown slash commands report a local error and are not submitted to the model. `Esc` returns from a secondary view to the transcript. Opening a view never grants authority. The workflow view can resolve an explicitly reviewed human gate using the same proposal validation as CLI; push remains in CLI.
- `/login` uses the existing browser-based ChatGPT flow. `/logout` identifies the active ChatGPT account and requires confirmation; report local disconnection separately from confirmed remote revocation. Both account actions are available only while no turn is active and do not rewrite any pinned model route. `/provider` exposes saved account and route information and explicit route/model selection for a new session; it does not provision custom credentials.
- Delivery order: toolkit spike → offline vertical slice (streaming, review, approve/deny) → Stop and CLI/TUI resume and recovery → shared auto-write and remaining scoped views/gates → pinned macOS preflight and separately authorized internal acceptance. Feature tests may be added sooner where they unblock a slice.

## Testing Decisions

- **Primary seam — production CLI/TUI entrypoints through a PTY.** Prefer key input, rendered output, and externally observable results over reducer or rendering internals. Inject deterministic provider responses through existing seams while exercising the real application and Tool Broker. Assert actual workspace bytes, receipts, process/lease release, and Git HEAD/index when relevant. Prior art: CLI PTY coverage and terminal-free shared-session tests for exact approvals, Stop, and no replay.
- Cover ordinary composer input vs approval focus, `Tab` reason entry, fresh/stale decisions, uninspectable reviews, scroll/resize, cleanup on exit, untrusted terminal output, unknown slash commands, bounded views, and selection of a non-latest saved session. Exercise provider sign-in/out success, failure, cancellation, and local-versus-remote logout reporting against fake account/browser adapters at the existing management seam; verify a mismatched pinned account never reaches inference.
- Compare both presentations with the same declared mode. In default mode prove exact review/approval and unchanged bytes on denied edit. In auto-write mode prove a valid direct edit leaves a checkpoint without a prompt, denied commands never start, protected edit classes still prompt, and previously opted-in sessions reopen without inherited authorization. Verify Git proposal denial or mismatch leaves HEAD/index unchanged and only the exact approved commit can advance its gate.
- Use a controlled active project check that signals readiness before sending Stop; verify the actual child process and lease are released. For no-replay, reopen after a durable edit and interruption, verify no second start/effect, and preserve a sentinel user edit. Exercise a missing outcome separately and expect an explicit unknown status, never automatic retries.
- **Internal macOS acceptance.** Pin the intended build and declared profile. For M9-AC-01, qualify the public BUG-04 v1 fixture as the candidate in default mode: observe streaming and diff before an explicit edit approval and verify the changed workspace with the independent oracle outside the agent workspace. For M9-AC-02, use fresh fixtures for denial, active Stop, recovery, and auto-write/CLI parity on the same intended build. A model-independent fixture can provide safety evidence; it cannot replace the real end-to-end task. Existing M8 passes are prior art only. Confirm the profile at preflight and obtain separate authorization before any live attempt.

## Out of Scope

- TUI-only permission policy, auto-write enabled by default, or opt-in carried across resume.
- Broad shell access, changes to isolation, automatic Git commit/push, or migration of every CLI command into the TUI.
- Live attach/control across processes, an event server, a new journal format, or a permanent multi-pane dashboard.
- Custom provider credential provisioning in the TUI, automatic provider fallback, and changing the route of an existing session.
- Inviting external pilot participants, reusing historical evidence as M9 signoff, or inferring live authorization from this spec.

## Further Notes

Sources: [M9 milestone](../../docs/milestones/0011-full-screen-tui.md) · [M9 acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) · [FSD TUI behavior](../../docs/spec/0001-go-coding-harness/fsd.md#7-cli-first-required-tui-after-core) · [ADR 0022: delivery order](../../docs/adr/0022-verify-tui-before-the-developer-pilot.md) · [ADR 0023: shared application and broker](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md) · [ADR 0024: auto-write](../../docs/adr/0024-scope-session-auto-write-to-direct-edits.md) · [Glossary](../../GLOSSARY.md) · [Public BUG-04 fixture and independent oracle](../../evals/bug-04/).
