# Signed-in ChatGPT model picker

Status: resolved — scoped implementation and integrated offline verification complete; independent two-axis review complete; review fix validated offline; integration merge and milestone signoff remain separate

Version: 1.1 · Setup/provider picker integrated at `529c26d`; [offline evidence and remaining limits](evidence/03-integrated-picker.md). No standalone-release catalog, live or milestone pass claimed.

The maintained specification, including Problem Statement, Solution, User Stories, Implementation Decisions, Testing Decisions, Out of Scope and Further Notes, is [PRD-0002](../../docs/spec/0002-chatgpt-model-picker/prd.md). This tracker entry publishes that specification without duplicating it.

Acceptance: [MC-01–MC-07](../../docs/spec/0002-chatgpt-model-picker/ats.md). Delivery: [M9.1](../../docs/milestones/0013-tui-startup-and-saved-default-routes.md). Decision: [ADR 0026](../../docs/adr/0026-load-chatgpt-catalog-on-model-selection.md).

## Comments

User approved automatic account-specific catalog loading and Retry/Back without manual Model ID fallback, and extended scope to `/provider` after choosing ChatGPT. API-key and custom endpoint flows are excluded. The production-PTY seam was proposed at publication and later explicitly confirmed by the user for implementation/integration work. Tickets 01–03 now record implementation and newly run offline evidence; publication itself was not test evidence. No live calls, release or milestone signoff is implied.
