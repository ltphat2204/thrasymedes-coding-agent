# Signed-in ChatGPT model picker

Status: ready-for-agent

Version: 1.0 · Specification published; implementation and verification pending

The maintained specification, including Problem Statement, Solution, User Stories, Implementation Decisions, Testing Decisions, Out of Scope and Further Notes, is [PRD-0002](../../docs/spec/0002-chatgpt-model-picker/prd.md). This tracker entry publishes that specification without duplicating it.

Acceptance: [MC-01–MC-07](../../docs/spec/0002-chatgpt-model-picker/ats.md). Delivery: [M9.1](../../docs/milestones/0013-tui-startup-and-saved-default-routes.md). Decision: [ADR 0026](../../docs/adr/0026-load-chatgpt-catalog-on-model-selection.md).

## Comments

User approved automatic account-specific catalog loading and Retry/Back without manual Model ID fallback, and extended scope to `/provider` after choosing ChatGPT. API-key and custom endpoint flows are excluded. The existing production-PTY seam is proposed here, not newly confirmed. No implementation tickets, code changes, live calls or acceptance evidence are implied by publication.
