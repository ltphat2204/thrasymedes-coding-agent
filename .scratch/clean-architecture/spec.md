# Clean Architecture for a shared Thrasymedes core

Status: ready-for-agent

Implementation: complete on verified candidate `9d30b5f` — final maintainer review pending; M9 TUI acceptance remains out of scope and pending. Original problem/solution and acceptance text below are retained as the historical motivation.

Revision: 1.3

Architecture decision: [ADR 0023 — Adopt Clean Architecture for the shared application core](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md).

## Problem Statement

Thrasymedes developers need to add a full-screen TUI and evolve the CLI without maintaining a second implementation of session, approval, or workflow behavior. The CLI now calls the shared application API for session, workflow, workspace, and management operations. The remaining gap is inside that API: `internal/app` still constructs concrete adapters, owns session and workflow orchestration tied to those adapters, and exposes infrastructure types. The current import check excludes `internal/app`. A shared facade therefore exists, but the application's dependency inversion is not complete.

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

## Implementation Plan and Evidence

The original goal and acceptance criteria remain unchanged. Reuse the existing shared API, agent loop, execution policy, CLI fixtures, and journal fixture; complete the missing boundaries rather than reimplementing their behavior. `ready-for-agent` is a triage label, not a completion claim. Each ticket records existing implementation, remaining work, and regressions to rerun. Acceptance checkboxes remain open until the corresponding boundary move and verification are complete.

### Delivery order

Follow each ticket's existing `Blocked by` links and verify each command group before moving on:

| Group | Tickets | Remaining focus |
|---|---|---|
| Session and workflow | [01](issues/01-shared-session-turn.md), [02](issues/02-chat-and-resume.md), [03](issues/03-alignment-and-ticket-workflow.md) | Put session lifecycle, route and workflow orchestration behind consumer-owned ports; wire concrete adapters at the executable. Preserve typed events, consent and recovery. |
| Workspace and Git | [04](issues/04-workspace-tools-and-undo.md), [05](issues/05-diff-and-pinned-review.md), [06](issues/06-git-proposals.md) | Retain shared broker policy; separate workspace, journal, Git and subprocess I/O from use cases and public contracts. |
| Remaining capabilities | [07](issues/07-accounts-models-and-probe.md), [08](issues/08-session-inspection-and-compaction.md), [09](issues/09-delegation-status.md), [10](issues/10-resources-preferences-and-memory.md), [11](issues/11-lsp-and-mcp.md) | Invert the remaining provider, storage and resource dependencies without changing CLI or trust behavior. |
| Integration and evidence | [12](issues/12-verify-layer-boundaries.md) | Enforce boundaries across all application orchestration, remove obsolete APIs, run the full suite, and update preparatory evidence without claiming M9 acceptance. |

As each group moves, place orchestration in the use-case layer, pure shared values in domain, and concrete I/O implementations in infrastructure. Define ports at their actual consumers and map persisted records and CLI output at their boundaries. Remove infrastructure types from use-case-facing requests, results and events. If `internal/app` remains as a transitional facade, it must not conceal adapter construction, business orchestration or outward dependencies from the import check. Reuse the existing interfaces where they fit; no new engine, event bus, DI framework or generic repository abstraction is needed.

### Final implementation and deterministic evidence at `9d30b5f`

[Final verification record](verification.md) contains exact candidate/environment/commands, results, sensitivity checks and limits. The shared session/workflow, inspection, Git/review, management/resource/workspace/LSP/MCP policies and child execution are inward with consumer-owned ports; concrete I/O is wired at the executable. The last delegation bridge, exact runtime assertions (including ordinary Open), session extensions, Workflow.OpenSession and app manual-compaction lifecycle are removed. `usecase/toolbroker` owns shared scope, direct/nested dispatch, Code Mode scheduling/receipts/budgets, hook sequence and planning-reader policy; concrete action validation/effects, worker isolation and physical leases stay outward. `ExecutePreparedAction` retains its existing ordering and is the sole direct/nested action execution policy.

The all-source AST guard covers app and every production internal/cmd file, including inactive platform/build-tag source, and fails unclassified roots. App is limited to inward aliases/single-call forwarders by a separate whole-package guard; it is not an exemption. Negative/positive guard fixtures verify sensitivity. Independent non-sessionruntime ports exercise ordinary and delegated Open/Turn without panic; real adapter/API/CLI fixtures retain actual effects, exact consent/denial, active-check stop, legacy pinned-route/prefix compatibility, unknown/no-replay, parallel children, leases, review, limits and crash recovery.

`go test ./... -json -count=1 -timeout=300s`: **261 top-level passes, zero failures**; relevant `-race` gates: **15 passes, no races**. Both optional real 45-second delegated and 60-second Code Mode deadline gates were separately enabled and passed. `TestM4TS01IndependentGate` remains explicitly skipped because its independent toolchain was not provisioned; no live/private evaluation or TUI result is claimed. SAD, ADR 0023 and ATS/M9 preparatory evidence are aligned. Maintainer final two-axis review remains separate from this deterministic implementation handoff.

### Verified baseline at `bb93dbb` (historical, not final evidence)

The reconciliation audit ran this deterministic subset successfully (`internal`, `internal/app`, and `cmd/thras` all reported `ok`):

```sh
go test ./internal ./internal/app ./cmd/thras -run '^(TestPackageBoundaries|TestSessionAPIWithoutTerminal|TestSessionOpenCancelsWhileWaitingForWorktreeLease|TestTicketWorkflowAPIWaitsForQAAndResumesInDependencyOrder|TestTicketWorkflowAPIDoesNotReplayIncompleteAttempt|TestResumeRouteReusesApprovedPlanWorkflow|TestCLIReadsAndResumesLegacyJournal)$' -count=1 -timeout=90s
```

- The [terminal-free tests](../../internal/app/session_api_test.go) verify typed streaming, per-action approval/denial, actual edits, unknown outcomes and resume without replay. Cancellation is exercised at the model transport and while opening a session waiting for a worktree lease; this is not evidence of stopping an active check subprocess through a terminal-free caller.
- The [workflow tests](../../internal/app/ticket_workflow_test.go) verify QA/dependency gates, interrupted-attempt refusal and approved-plan resume routing.
- The [legacy CLI test](../../cmd/thras/legacy_journal_test.go) verifies pinned-route resume and preserves the existing journal prefix while appending new records.
- The [import test](../../internal/architecture_test.go) passes for the named layers but skips `internal/app`. Its current green result is a baseline, not evidence of completed dependency inversion.

Other regressions linked in the tickets were verification targets, not claims of execution in that baseline audit. The final candidate's complete deterministic run and exact optional skips are recorded separately above and in [verification.md](verification.md). No live provider, full-screen TUI or M9 acceptance was run.

## Out of Scope

- Full-screen TUI implementation, a prototype TUI, M9 internal acceptance, and the developer pilot.
- New CLI behavior, additional providers or tools, permission policy changes, and persisted-data migration.

## Further Notes

- The current terminal chat belongs to the CLI. M9 remains responsible for verifying a real task through the macOS TUI and demonstrating CLI-equivalent permissions, session behavior, and recovery.
- The existing [SAD](../../docs/spec/0001-go-coding-harness/sad.md), [M9 acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui), and [M9 milestone](../../docs/milestones/0011-full-screen-tui.md) anchor the change.
- Preserve [ADR 0002 on brokered tool execution](../../docs/adr/0002-broker-all-tool-execution.md), [ADR 0005 on Git proposals](../../docs/adr/0005-gate-git-actions-on-reviewed-proposals.md), and [ADR 0022 on TUI delivery order](../../docs/adr/0022-verify-tui-before-the-developer-pilot.md). ADR 0023 governs inward dependencies, consumer-owned ports, and manual composition.
