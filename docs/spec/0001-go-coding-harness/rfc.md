# RFC-0001 v0.13 — Thrasymedes Go Coding Harness

**Status** — Proposed system architecture, with accepted decisions below. This revision adds the scoped M9 session auto-write decision to the shared CLI and TUI design. See the [SAD](sad.md#5-go-package-and-module-boundaries) for the implementation status.

**Original proposal date** — 2026-11-19.

Thrasymedes proposes a local-first Go harness for software engineering. Its rationale is to combine a small coding-agent surface with inspectable programmatic tool execution, recoverable sessions, and explicit control over workflow and permissions. Reuse portable standards and client libraries where they support the harness while retaining ownership of agent behavior.

See the [feature index](README.md) for the product scope, requirements, architecture, functional design and acceptance criteria extracted from this RFC.

## Accepted decisions

- [ADR-0001](../../adr/0001-own-the-go-harness.md) · Own the Go coding harness
- [ADR-0002](../../adr/0002-broker-all-tool-execution.md) · Broker direct and programmatic tool execution
- [ADR-0003](../../adr/0003-target-macos-and-node-projects.md) · Target macOS and Node.js projects first
- [ADR-0004](../../adr/0004-use-hybrid-workspaces.md) · Use direct and isolated workspaces
- [ADR-0005](../../adr/0005-gate-git-actions-on-reviewed-proposals.md) · Gate Git actions on reviewed proposals
- [ADR-0006](../../adr/0006-stage-coding-delegation.md) · Stage coding delegation before parallel writes
- [ADR-0008](../../adr/0008-use-chatgpt-plan-for-openai-inference.md) · Use the official ChatGPT plan flow for OpenAI inference
- [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md) · Require verified isolation for Code Mode
- [ADR-0010](../../adr/0010-journal-compaction-attempts-and-checkpoints.md) · Journal compaction attempts and checkpoints
- [ADR-0013](../../adr/0013-enforce-git-approvals-from-task-start.md) · Enforce Git approvals from task start and commit by ticket
- [ADR-0015](../../adr/0015-isolate-internal-benchmark-grading.md) · Isolate internal benchmark grading from the coding agent
- [ADR-0020](../../adr/0020-use-m8-to-diagnose-core-weaknesses.md) · Scope M8 to a bounded diagnostic benchmark and separate readiness evidence
- [ADR-0022](../../adr/0022-verify-tui-before-the-developer-pilot.md) · Finish M8, verify the TUI internally, then run the developer pilot
- [ADR-0023](../../adr/0023-share-the-application-and-tool-broker-between-presentations.md) · Adopt Clean Architecture for the shared CLI and TUI core
- [ADR-0024](../../adr/0024-scope-session-auto-write-to-direct-edits.md) · Scope session auto-write to direct edits
- [ADR-0025](../../adr/0025-separate-tui-setup-defaults-from-session-authority.md) · Separate planned pre-session TUI setup and saved defaults from session authority

The four interview decisions referenced as ADR-011 through ADR-014 in RFC v0.9 are recorded here as ADR-0003 through ADR-0006 in repository order.

## Design influences

| System | Borrow | Avoid copying |
|---|---|---|
| Pi | Small primitive tool set, transparent CLI, simple sessions | Its runtime/process dependency, over-general extension framework |
| Claude Code | Context budgeting, compaction, prefix stability, isolation of noisy intermediate work | Assuming undocumented internals or exact thresholds |
| OpenCode | Code Mode orchestration, deferred tool exposure and namespace search | Building an entire client/server platform before needed |
| Aider | Reliable edits; potentially repository map later | Complexity of model-specific edit formats in v1 |
| Codex | Permission boundary, OS sandbox concepts | Reimplementing privileged OS isolation primitives |
| Agent Skills standard | Portable skill discovery/activation | Vendor-specific implicit config imports |
| Superpowers / Spec Kit | Optional task checklists / plans for appropriate workflow profiles | Forcing heavyweight planning on every edit |
| Matt Pocock skills | Composable grill/spec/tickets/implement/review/retro; user alignment, vertical slices, two-axis review | Hardcoding evolving prompts, mandatory PRDs for simple fixes, speculative universal context limits |
| rlm-harness / feedback-harness | Feedback provenance and proposed improvements | Unverified rules becoming permanent instructions |
| Official MCP Go SDK | Protocol transports and schemas | Reimplementing JSON-RPC, OAuth, MCP lifecycle |
## Open technical decisions

1. **Script interpreter:** validate Goja vs an alternative in a 1-week spike: synchronous tool bridge, interrupts, cancellation, heap control, compatibility, crash behavior. Prefer simplicity; no promise of full Node.js semantics.
2. **Sandbox backend:** validate a macOS isolation backend against [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md) and document supported platform versions and limitations.
3. **Logging policy:** redacted structured trace by default, optional restricted raw outputs; define retention and encryption needs.
4. **Tools exposure:** direct 4 primitives + Code Mode, or Code Mode-only with emergency direct fallback; benchmark rather than assume.
5. **Workflow thresholds:** start with deterministic risk tags and explicit override; calibrate escalation thresholds on real repositories.
6. **Personalization storage:** start with YAML files + session event references; use a database only when query volume and migration needs justify it.
7. **TUI library:** Bubble Tea is a candidate; decide after M8 core/CLI stabilization with a simple UI spike. Never make the agent core depend on it.
8. **Provider metadata:** M3 uses [configured exact-route limits](fsd.md#token-budget-rule); provider metadata discovery, refresh, and pricing remain open. Unknown windows and pricing must not be guessed.

## Primary references, checked 2026-11-19

- Pi Code Mode: https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/codemode.md
- OpenCode tools / Code Mode: https://opencode.ai/docs/tools/
- Claude Code session/context guidance: https://claude.com/resources/articles/using-claude-code-session-management-and-1m-context
- Anthropic code execution with MCP: https://www.anthropic.com/research/code-execution-with-mcp
- Official MCP Go SDK: https://github.com/modelcontextprotocol/go-sdk
- Agent Skills specification: https://github.com/agentskills/agentskills
- Goja JavaScript interpreter: https://github.com/dop251/goja
- Official OpenAI Go SDK / Responses: https://github.com/openai/openai-go
- Sign in with ChatGPT for local open-source apps: https://developers.openai.com/siwc/token-sharing-open-source
- Official Google GenAI Go SDK: https://github.com/googleapis/go-genai
- Google Gemini function calling: https://ai.google.dev/gemini-api/docs/function-calling
