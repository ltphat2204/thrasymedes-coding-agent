# PRD-0001 — Thrasymedes

- **Status**: Draft
- **Revision**: 0.24
- **Source**: [RFC-0001](rfc.md)
- **Evaluation input**: [Evaluation case catalog](../../../evals/case-catalog.yaml)

## Problem and audience

Developers working on local repositories need help completing coding tasks they can verify and accept. They need to see what the agent changed, protect work already in progress, control consequential actions, and resume long tasks without repeating changes or commands that already took effect.

Thrasymedes targets the author and a small group of opt-in developers working on TypeScript and JavaScript repositories on macOS. It is a local-first coding agent distributed as the `thras` CLI, with model calls routed through the user's configured provider accounts.

## Core user journeys

1. Run a coding task from the terminal, follow streamed progress, and inspect the proposed patch and test evidence.
2. Resume an interrupted or long-running task with the relevant context and execution history intact.
3. Work in a dirty repository or an isolated worktree, review agent-only changes, and restore an agent checkpoint when doing so is safe.
4. Inspect or select a provider and model, understand usage and failures, and approve Git actions individually.
5. Use repository instructions, skills, and diagnostics. For larger tasks, inspect the chosen workflow and delegate bounded exploration or review.
6. Open `thras` directly into the TUI, complete connection setup when necessary, and reuse an explicitly saved default without changing the identity or authority of existing sessions.

## Product requirements

| ID | Requirement | Delivery |
|---|---|---|
| PR-01 | Run interactive and one-shot coding tasks with streaming, cancellation, machine-readable output, and basic approvals. An agent can inspect and edit files and run project checks. For multi-file work, the operator can opt a non-delegated direct run into one extra model response without weakening approvals or raising the ordinary default. | M0; [M8 stabilization](../../milestones/0009-internal-benchmark.md), [ADR 0021](../../adr/0021-opt-in-to-a-seventh-coding-response.md) |
| PR-02 | Support multiple locally saved ChatGPT registrations with explicit active-account selection and isolated credentials; never rotate accounts. Let each new session explicitly select the active ChatGPT connection or a named custom endpoint and a model scoped to that route. Fetch live catalogs independently; accept an explicit model ID when a custom catalog is unavailable. Pin routes through resume, report capability evidence and quota uncertainty, and never switch routes or billing paths automatically. Reject legacy round-robin routes with migration guidance. | [M1](../../milestones/0002-provider-management.md); [ADR-0008](../../adr/0008-use-chatgpt-plan-for-openai-inference.md) |
| PR-03 | Execute multi-step workspace inspection and approved edits through Code Mode with the same authorization rules as direct calls. Preserve inspectable traces and bound the output returned to the model. Enable Code Mode automatically when macOS isolation is verified; otherwise leave direct tools available. Discover root npm project checks without user setup and let scripts summarize completed check logs; running a check remains a separate, approved direct action. No arbitrary shell in M2. | [M2](../../milestones/0003-code-mode.md); [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md) |
| PR-04 | Manage context on long tasks and resume sessions after interruption or crash without replaying completed side effects. Explain when the context budget prevents further work. Let developers explicitly carry a completed work unit's decisions and verification into a fresh session without transferring approvals. | [M3](../../milestones/0004-context-and-persistence.md); [ADR-0010](../../adr/0010-journal-compaction-attempts-and-checkpoints.md) |
| PR-05 | Support direct edits, isolated worktrees, agent-only diffs, and conflict-aware restore. Provide TypeScript and JavaScript navigation and diagnostics across packages. | M4 |
| PR-06 | Apply project instructions and workspace skills, let developers approve reviewed MCP tools once, support observational hooks and bounded coding docs, and let developers manage project memory and explain scoped preferences. See [MCP approval ADR](../../adr/0012-pin-mcp-approval-to-reviewed-tools.md). | [M5](../../milestones/0006-skills-mcp-hooks-and-memory.md) |
| PR-07 | Select an explainable workflow by default using the M5 preference snapshot, keeping trivial work direct. Use fresh contexts for tickets and review. Persist human gates, protect Git-backed tasks from unapproved actions, and require separate approval for per-ticket commits, pushes, and PR creation. | [M6](../../milestones/0007-workflow-and-git-approvals.md); [ADR-0013](../../adr/0013-enforce-git-approvals-from-task-start.md) |
| PR-08 | Let developers opt into bounded foreground delegation on a CLI task. Permit concurrent read-only work and one writer per workspace without waiving approvals. Make child scopes, results, traces, and usage/cost inspectable after a stop. | [M7](../../milestones/0008-lightweight-delegation.md); [ADR-0006](../../adr/0006-stage-coding-delegation.md) |
| PR-09 | Deliver a transcript-first full-screen TUI after CLI and core stabilization. Preserve the same permissions, sessions, and approval semantics as the CLI, including a shared [explicit auto-write opt-in](../../adr/0024-scope-session-auto-write-to-direct-edits.md) for eligible direct edits without weakening command or Git gates. | [M9](../../milestones/0011-full-screen-tui.md) |
| PR-10 | Make bare `thras` and explicit TUI startup usable before a session exists: preserve saved and explicit invocation routes, and guide connection setup using local prerequisites. With no default, suggest a connection for model selection when one is preferred; otherwise show a navigable route menu, also used for broken defaults. Reuse explicit provider-specific sign-in and safely save a shared default after explicit setup completion. Separate remembered credentials, defaults and pinned sessions; preserve non-TUI CLI behavior, no fallback/probe/retry, and all tool authorization boundaries. | [M9.1 follow-up](../../milestones/0013-tui-startup-and-saved-default-routes.md); [ADR 0025](../../adr/0025-separate-tui-setup-defaults-from-session-authority.md) |

## Delivery and success criteria

- **First working CLI (M0)**. Fix one TypeScript or JavaScript bug using a live configured provider, run a project test, and resume the session.
- **Coding core (M0–M7)**. Deliver PR-01 through PR-08. Each milestone includes deterministic checks, at least one end-to-end coding fixture, captured metrics, and a documented failure review.
- **[Level 1 internal evaluation (M8)](../../milestones/0009-internal-benchmark.md)**. Use the CLI and existing evaluator to diagnose weaknesses and verify targeted fixes on three public macOS TypeScript/JavaScript cases. Defer the private matched benchmark and delegation study under [ADR 0020](../../adr/0020-use-m8-to-diagnose-core-weaknesses.md). An unresolved result can close the diagnostic report, but moving to M9 requires the coding and safety evidence in [ATS §21.6](ats.md#216-level-1-exit-gate--complete-m8-before-tui).
- **[TUI (M9)](../../milestones/0011-full-screen-tui.md)**. After M8, internally verify an end-to-end TUI task and parity with CLI permissions, approvals, stopping and recovery. Do not depend on external feedback to complete M9.
- **[Startup follow-up (M9.1)](../../milestones/0013-tui-startup-and-saved-default-routes.md)**. Post-alpha follow-up: verify pre-session setup, saved-route/credential separation, preserving configuration writes, and resume/CLI safety through deterministic production-entrypoint tests. This does not replace M9's unpassed live acceptance or alter its release waiver. See [working spec](../../../.scratch/tui-startup-onboarding/spec.md).
- **[Level 2 developer pilot (M8.5)](../../milestones/0010-developer-pilot.md)**. After M8 and M9, observe opt-in developers doing real tasks through the TUI, with CLI support when needed. Track accepted outcomes, interventions, review and repair time, usefulness and trust. Use the retrospective to prioritize core and TUI improvements. [ADR 0022](../../adr/0022-verify-tui-before-the-developer-pilot.md) records this delivery order.

## Scope boundaries

- Initial platform and evaluation scope covers macOS and TypeScript/JavaScript coding tasks. General-purpose autonomous research and production rollout gates are outside this PRD.
- Parallel writing agents on isolated worktrees remain a post-core target (M10+). The initial coding core includes lightweight delegation under PR-08.
- The evaluation catalog proposes cases. Benchmark outcomes depend on executable fixtures, pinned starting states, and independent grading.

- Advanced autonomous preference learning, remote execution, collaboration, heavyweight workflow contracts and additional indexing infrastructure are deferred.
- Use portable skills and standard MCP integration. Broad browser automation and proprietary skill formats are outside initial scope.
