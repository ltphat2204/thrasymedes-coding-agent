# 01: Enforce and explain context budgets

**What to build:** The CLI sizes requests against the session's exact model route, explains the budget locally, and fails with a useful receipt when the request cannot fit. This slice establishes the budget and error behavior without attempting compaction yet.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Load context and output limits from trusted user configuration once per invocation for the resolved endpoint, account, and model. Script the same model ID on two endpoints with different limits. Correct limits on a later resume without changing the session's route or trusting workspace configuration.
- [ ] Reserve output headroom and count redacted model input, including instructions, history, tool schemas, and results, once at one estimated token per byte. With no configured limits, enforce the labeled 64 KiB local input ceiling. Keep estimates separate from provider-reported usage.
- [ ] `thras context --explain SESSION_ID` shows the applicable budget, source, and largest contributors using local data only. Verify that inspection does not contact a provider and that a fitting request still proceeds on its pinned route.
- [ ] Refuse input that cannot fit before calling the provider. Classify an explicit provider context rejection as `CONTEXT_BUDGET_EXHAUSTED` without retry; keep quota, authentication, and unrelated failures distinct. Show the estimate, limit and source, attempt count, and actionable next step. Persist the receipt when the journal is writable.

[Parent spec](../spec.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · **Covers:** budget, inspection, and error portions of M3-AC-01.
