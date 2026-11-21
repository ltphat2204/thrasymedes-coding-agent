# M5 — Skills, MCP, hooks, memory and bounded coding documentation

[PRD](../spec/0001-go-coding-harness/prd.md) · [MCP approval ADR](../adr/0012-pin-mcp-approval-to-reviewed-tools.md) · [ATS milestone](../spec/0001-go-coding-harness/ats.md#m5--skills-mcp-hooks-memory-and-bounded-coding-documentation)

## Scope

- Global and workspace-root `AGENTS.md`, workspace-only skills, persistent reviewed MCP grants, observational hooks, opt-in docs fetch, explicit project memory editing, and preference editing/resolution/explanation.

Nested/path-scoped `AGENTS.md` is deferred to a later milestone; no milestone is assigned yet.

## Acceptance criteria

- M5-AC1–AC2: CLI explains global and workspace-root guidance, reports deterministic conflicts and marks free-form prose unchecked, loads skills only from the workspace skill directory, and reuses broker-checked MCP approval without trusting new or changed tools.
- M5-AC3–AC4: Docs fetch enforces destination and size/time limits; stale or revoked memories stay out of context, and current and recorded preference conflicts are explained without weakening broker policy.
- Exit requires an independently verified scripted CLI coding fixture, metrics, and failure review.

**Status:** Verified. See the [M5 exit-gate evidence](../../evals/m5/README.md) for the fixture, integrated tests, outcome counts, and failure review. The M5 gate does not require a live provider or external MCP service.

See the [shared M0–M7 requirements](README.md).
