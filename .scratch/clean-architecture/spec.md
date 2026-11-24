# Clean Architecture for a shared Thrasymedes core

Status: ready-for-agent

Revision: 1.1

Architecture decision: [ADR 0023 — Adopt Clean Architecture for the shared application core](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md).

## Problem Statement

Thrasymedes developers need to add a full-screen TUI and evolve the CLI without maintaining a second implementation of session, approval, or workflow behavior. The CLI already shares session opening and turn execution across `run`, `chat`, and `resume`, but it still owns parts of alignment, resume, and ticket orchestration. Other commands call concrete storage and execution packages directly. The application code also constructs infrastructure dependencies. This makes terminal behavior, business rules, and I/O difficult to change or test independently.

## Solution

Move all CLI business operations behind one presentation-independent use case layer. Keep the existing terminal and automation contracts. Prove that the CLI and a caller without a terminal can use the same API and observe the same approval, cancellation, and recovery behavior. Deliver the refactor in groups of commands, starting with session and workflow. M9 can then build its TUI on the shared core.

## User Stories

1. As a CLI developer, I want commands and flags to work as before, so that I can upgrade without changing how I use Thrasymedes.
2. As an automation author, I want text, JSON, JSONL, and exit codes to remain compatible, so that existing scripts keep working.
3. As an automation author, I want non-interactive commands to retain their approval behavior, so that unattended runs cannot grant consent.
4. As a developer returning to a session, I want to resume data saved before the refactor, so that I can continue without converting my records.
5. As a developer using a pinned model route, I want resume to keep the original route rules, so that a new account or endpoint selection cannot silently change the session.
6. As a TUI implementer, I want to open a session and run a turn through the same use cases as CLI, so that both interfaces follow the same rules.
7. As a TUI implementer, I want typed progress and outcome events, so that I can render streaming activity without parsing terminal output or the journal.
8. As a developer approving an action, I want my decision bound to the reviewed action, so that consent cannot authorize another edit or Git proposal.
9. As a developer denying an action, I want the denied effect to be absent from my workspace, so that reviewing a proposal is safe.
10. As a developer stopping a turn, I want cancellation to reach active work, so that I can interrupt it through either presentation.
11. As a developer recovering an interrupted session, I want completed actions to stay completed and unknown tool outcomes to remain visible, so that recovery does not replay effects or imply success.
12. As a developer working through tickets, I want dependency order and human gates to follow the same rules across callers, so that switching interfaces cannot advance blocked work.
13. As a developer reviewing a workspace, I want shared operations for checks, diffs, workspace checkpoints, and undo, so that both presentations give me the same view of my work.
14. As a developer preparing a commit, push, or pull request, I want the same Git proposal and approval rules, so that the reviewed scope controls the action.
15. As a developer using Code Mode, I want every nested tool call to pass through the Tool Broker, so that permissions, approval, and trace apply consistently.
16. As a developer managing accounts or models, I want shared route, catalog, and probe operations, so that model selection follows consistent rules.
17. As a developer inspecting a session, I want shared context, compaction, handoff, trace, and child session status operations, so that the presentation can show the same session evidence.
18. As a developer configuring resources, preferences, memory, LSP, or MCP, I want the same operations across callers, so that each presentation respects the same settings and controls.
19. As a maintainer, I want package imports to enforce the layer boundaries, so that future presentation work can reuse the core without introducing infrastructure coupling.
20. As a maintainer, I want each command group to pass regression checks before the next move, so that behavioral changes are easier to isolate.
21. As an M9 maintainer, I want evidence that the shared API works independently of a terminal, so that I can build the TUI and verify its behavior through the required macOS acceptance scenarios.

## Implementation Decisions

- Use four named layers under the internal Go tree. Domain owns pure types and rules for sessions, workflow, approvals, and execution outcomes and depends only on the standard library. Use case owns the agent loop and orchestration and depends inward on domain. Infrastructure implements the I/O adapters. Presentation owns the CLI and provides a separate package boundary for the future TUI. Group files by capability and split packages where an import boundary is needed.
- Keep manual constructor wiring, process signal handling, and final exit in the executable composition root. Preserve the dedicated `codemode-worker` process entry. Presentation owns arguments, flags, terminal input and approval prompts, formatting, and exit-code mapping. It accesses business capabilities through use cases.
- Use typed requests, results, events, and errors. Propagate context to cancellable operations. Reuse approval and streaming callbacks. Separate the use case event contract from persisted records and CLI wire output, with explicit mapping at the respective boundaries. Define narrow outbound ports in the use cases that consume them. Infrastructure provides concrete implementations for persistence, model services, filesystem, Git, subprocesses, LSP, MCP, and Code Mode.
- Start with opening, running, and resuming sessions, alignment, planning, and ticket workflow. Move session lifecycle, provider route selection, gate decisions, workflow transitions, and recovery behind the shared API. Keep the interactive chat input and rendering loop in presentation.
- Next move workspace operations and Git proposals. Separate broker policy and approval/trace ordering from concrete I/O a group of operations at a time. The Tool Broker remains the sole path for executing tool calls, including nested Code Mode calls. Preserve schema and policy checks, request recording before prompting, decision and start recording before effects, and result recording after execution. Retain writer lease, unknown outcome, and recovery semantics.
- Complete the migration for accounts, models, probe, context, compaction, handoff, trace, delegation status, resources, preferences, memory, LSP, and MCP. Remove direct CLI calls to infrastructure after their use cases are in place.
- Keep the public CLI contract and persisted data formats compatible. Internal Go APIs may change. Existing data opens in place without a migration.
- Follow ADR 0023 for the shared core and Tool Broker boundary. Keep the SAD package tree aligned with implementation, and link the decision and core verification evidence to the M9 milestone and ATS as preparation for TUI acceptance. Update glossary definitions only if an agreed domain meaning changes.

## Testing Decisions

- Establish the baseline at the existing CLI entry point and rerun affected tests after each command group. Assert observable behavior including output, exit codes, policy decisions, recorded outcomes, and workspace effects. Reuse existing process fixtures for chat, provider routes, planning, Git gates, worktrees, and Code Mode.
- Add one caller at the shared application boundary with no terminal. Use deterministic dependencies to exercise session open, streaming, approval and denial, cancellation, and resume through the same API the CLI calls. Verify actual workspace effects, including approval scoped to the reviewed action, no effect after denial, and no replay after recovery. Preserve unknown outcomes as such. Reuse existing session, broker, and interrupted-workflow fixtures where practical.
- Verify compatibility with pre-refactor session and journal data through normal CLI read and resume paths. Keep fixtures through package moves, including the process-entry tests that launch the worker.
- Add one package import check for the dependency rules. Check that domain stays standard-library-only, use cases do not import presentation or concrete infrastructure, and presentation routes business operations through use cases. Run `go test ./...` before handoff.

## Out of Scope

- Full-screen TUI implementation, a prototype TUI, M9 internal acceptance, and the developer pilot.
- New CLI behavior, additional providers or tools, permission policy changes, and persisted-data migration.
- Separate implementation tickets. This working spec is the tracker item for the agreed refactor.

## Further Notes

- The current terminal chat belongs to the CLI. M9 remains responsible for verifying a real task through the macOS TUI and demonstrating CLI-equivalent permissions, session behavior, and recovery.
- The existing [SAD](../../docs/spec/0001-go-coding-harness/sad.md), [M9 acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui), and [M9 milestone](../../docs/milestones/0011-full-screen-tui.md) anchor the change.
- Preserve [ADR 0002 on brokered tool execution](../../docs/adr/0002-broker-all-tool-execution.md), [ADR 0005 on Git proposals](../../docs/adr/0005-gate-git-actions-on-reviewed-proposals.md), and [ADR 0022 on TUI delivery order](../../docs/adr/0022-verify-tui-before-the-developer-pilot.md). ADR 0023 governs inward dependencies, consumer-owned ports, and manual composition.
