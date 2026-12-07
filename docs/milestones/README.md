# Delivery milestones

The [Acceptance Test Specification](../spec/0001-go-coding-harness/ats.md) defines the detailed tests, evaluation protocols, and exit criteria.

Every milestone from M0 through M7 requires deterministic tests, at least one end-to-end coding fixture, captured metrics, and a documented failure review. Passing all eight milestones completes the coding core. Delivery order after the coding core is **M8 → M9 → M8.5** ([ADR 0022](../adr/0022-verify-tui-before-the-developer-pilot.md)): clear the internal CLI gate, build and verify the TUI internally, then invite a small TUI-first pilot. IDs and filenames are unchanged. M10+ covers the post-core parallel-writing target.

## Release exception

For `v0.1.0-alpha.1`, the maintainer explicitly requested closing the remaining M9 tickets and preparing a release. M9 administrative closure **does not mean M9 passed**: the live gate is waived/deferred for release, evidence is retained, and neither acceptance criterion is marked passed. The normal M8 → M9 → M8.5 acceptance order is unchanged; no pilot invitation follows from the exception. See [M9's disposition](0011-full-screen-tui.md#administrative-closure-and-release-exception) and the [ATS](../spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).

## Index

Use `NNNN-short-title.md` with the next unused four-digit number for new files. Keep existing filenames stable. Milestone IDs such as M8.5 and M10+ identify delivery phases in the ATS, independently of file numbering.

| Milestone | Document |
|---|---|
| M0 | [Minimal end-to-end Go coding agent and CLI](0001-cli-and-agent-loop.md) |
| M1 | [Dedicated Provider Management](0002-provider-management.md) |
| M2 | [Code Mode + macOS safety vertical slice](0003-code-mode.md) |
| M3 | [Context, compaction and persistence](0004-context-and-persistence.md) |
| M4 | [macOS/Node coding intelligence and safe workspace](0005-code-intelligence-and-workspace.md) |
| M5 | [Skills, MCP, hooks, memory and bounded coding documentation](0006-skills-mcp-hooks-and-memory.md) |
| M6 | [Personalization, adaptive engineering workflow and Git approvals](0007-workflow-and-git-approvals.md) |
| M7 | [Lightweight coding delegation B](0008-lightweight-delegation.md) |
| M8 | [Level 1 internal pre-pilot benchmark and core stabilization](0009-internal-benchmark.md) — passed |
| M9 | [Required full-screen TUI](0011-full-screen-tui.md) — administratively closed for alpha release by maintainer waiver; live acceptance not demonstrated, M9-AC-01/02 pending validation; no pilot opening |
| M9.1 | [TUI startup and saved default routes](0013-tui-startup-and-saved-default-routes.md) — post-alpha follow-up in progress; integrated offline evidence and independent picker review complete, milestone signoff pending; signed-in ChatGPT model picker implemented with integrated offline MC-01–MC-07 evidence at the production-entrypoint test-executable PTY seam; standalone catalog/live validation not claimed, not a substitute for M9 live acceptance |
| M8.5 | [Level 2 small developer pilot (TUI first)](0010-developer-pilot.md) |
| M10+ | [Explicit target C: parallel coding agents](0012-parallel-coding-agents.md) |
