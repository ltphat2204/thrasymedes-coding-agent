# 07: Complete a scripted coding fixture on a custom endpoint

**What to build:** A developer can run a coding fixture against a custom OpenAI-compatible Chat Completions endpoint. The model can request broker-approved work and continue from the results without replaying an edit or project check.

**Blocked by:** [05 — List and run a model on a custom endpoint](05-run-a-model-on-a-custom-endpoint.md).

**Status:** resolved

- [x] Exercise a scripted custom endpoint through the CLI. A completed streamed tool call goes through the Tool Broker, and the endpoint receives the result with the corresponding call ID before returning its reply.
- [x] Verify the fixture with observable workspace changes and an approved project check. Denied approvals or incomplete calls cannot change files or start processes. Interruption and rate limits cannot replay completed tools or cause route fallback.
- [x] Capture provider-reported usage when present, distinguish observed limits from configured budgets, and display unprovided quota as `unknown`. Include elapsed time, tool and approval counts, verifier outcome, and a failure review.

[Parent spec](../spec.md) · Covers custom coding and usage evidence in M1-AC-03.

## Comments

- [Redacted offline evidence](../../../evals/custom-chat-coding/evidence.md) records the positive fixture, negative cases, timing, counts, and independent verifier result. The adapter only publishes indexed calls after a valid `tool_calls` finish and `[DONE]`; the existing Tool Broker still owns approvals and effects.
- No live traffic or billing fallback. Pool and saved-route resume are outside this ticket.
