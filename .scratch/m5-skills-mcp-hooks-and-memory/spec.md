# M5 — Skills, MCP, hooks, memory and bounded coding documentation

Status: resolved · Version: 1.2 · [Verified M5 exit gate](../../evals/m5/README.md)

[PRD](../../docs/spec/0001-go-coding-harness/prd.md) · [SR-06](../../docs/spec/0001-go-coding-harness/srs.md#sr-06) · [FSD](../../docs/spec/0001-go-coding-harness/fsd.md#skillsinstructions) · [ATS M5](../../docs/spec/0001-go-coding-harness/ats.md#m5--skills-mcp-hooks-memory-and-bounded-coding-documentation) · [Milestone](../../docs/milestones/0006-skills-mcp-hooks-and-memory.md) · [MCP ADR](../../docs/adr/0012-pin-mcp-approval-to-reviewed-tools.md)

## Problem Statement

Developers need project guidance, external tools, and durable project context without repeating routine approvals or letting repository files and remote content silently grant authority.

## Solution

Load global guidance from the user-owned Thrasymedes config directory and project guidance from the selected workspace root, persist approvals for reviewed MCP tools, and keep instructions, preferences, memory, and Tool Broker authority separate. Make resolution and refusal visible from the CLI.

## User Stories

1. As a developer, I want to see which instructions applied and which conflicted, so that I can explain the agent’s behavior.
2. As a developer, I want skills loaded only from `.agents/skills/` and only read in full when selected, so that unrelated skills stay out of the task.
3. As a developer, I want to approve a displayed MCP inventory once, so that unchanged tools work across sessions without repetitive prompts.
4. As a developer, I want changed or new tools blocked until reviewed, so that a server update cannot expand authority silently.
5. As a maintainer, I want observational lifecycle hooks, so that I can see outcomes without changing broker decisions.
6. As a developer, I want bounded opt-in coding documentation, so that useful references do not enable general browsing or leak credentials.
7. As a developer, I want to explicitly save, inspect, update, and forget project facts, so that useful context survives without the agent writing durable memory on its own.
8. As a developer, I want stale and other-workspace memories excluded, so that unrelated or outdated evidence does not steer the task.
9. As a developer, I want scoped preferences explained, including exclusions, so that I can resolve conflicts without changing tool policy.
10. As a maintainer, I want a verified coding fixture with refusal evidence, so that M5 closure is based on observable behavior.

## Implementation Decisions

- Load optional global and workspace-root `AGENTS.md` files, regardless of the starting subdirectory. The repository cannot select the global file. Global guidance wins recognized project conflicts; explain both sources and the versioned precedence. Compare keyed declarations and literal negations locally and explicitly mark free-form prose unchecked. Neither file grants permissions. `.agents/skills/` is the sole skill source: no external directories, compatibility imports or symlink escapes. Surface duplicate names. Reading a skill grants no execution rights.
- Use the official MCP Go SDK for stdio and HTTP. Explicit user-authorized install or first load permits discovery; it does not grant tool calls. Approve the displayed server configuration and inventory once and persist the grant across sessions. Changed command or URL requires reapproval; new or changed tools stay blocked while unchanged tools keep working. The broker checks every call.
- Keep typed hooks observational only in M5; failures cannot authorize or replay an action.
- Disable docs fetch by default. When enabled, require an explicit HTTPS host allowlist, block private/local destinations, reject redirects, and send no credentials. Ordinary query parameters are permitted, but known credentials are rejected in raw or decoded URLs. Enforce a 10-second total timeout, a 1 MiB response cap, and a separate smaller model-visible text cap.
- Only explicit developer action creates or updates durable project memory. Keep provenance, allow inspection and forgetting, and exclude stale records until reviewed. Memory is evidence, not authority.
- M5 owns explicit preference editing, resolution, and explanation. Exclude genuinely conflicting applicable entries and explain the competing sources. `thras prefs explain --session ID` reads the latest journaled explanation in the original workspace, without consulting current preference files. Hard policy always wins. M6 consumes the snapshot for workflow choices.

## Testing Decisions

Use the existing scripted-provider CLI and broker approval seams, with controlled MCP servers and docs endpoints. Exercise the public CLI across fresh sessions and workspaces. Assert observable refusal before effects, approval reuse and inventory drift, memory staleness, conflict explanations, and network bounds rather than internal types. Independently verify the coding fixture and record revision, metrics, skips, and failure review against M5-AC1–AC4.

## Out of Scope

Nested/path-scoped `AGENTS.md` (deferred to a later milestone), external skill sources, arbitrary project plugins, general browsing, a vector store, automatic memory writes or preference activation, expanded MCP OAuth, M6 workflow/Git approvals, and M7 delegation.

## Further Notes

| Ticket | Deliverable |
|---|---|
| [01](issues/01-load-and-explain-project-instructions-and-skills.md) | Scoped instructions and workspace skills |
| [02](issues/02-broker-mcp-tools.md) | MCP discovery, reviewed grants, and broker receipts |
| [03](issues/03-emit-typed-lifecycle-hooks.md) | Observational lifecycle hooks |
| [04](issues/04-fetch-bounded-coding-docs.md) | Bounded brokered docs fetch |
| [05](issues/05-manage-provenanced-project-memory.md) | Explicit, provenanced project memory |
| [06](issues/06-compile-and-explain-scoped-preferences.md) | Scoped preference editing and explanation |
| [07](issues/07-prove-the-m5-exit-gate.md) | Scripted CLI fixture and evidence |
