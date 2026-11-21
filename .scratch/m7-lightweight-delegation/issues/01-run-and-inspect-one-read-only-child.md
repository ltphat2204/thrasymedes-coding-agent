# 01: Run and inspect one read-only child

**What to build:** From an opted-in one-shot task, run one fresh read-only child and get a short result linked to its evidence. Inspect the child's scope, outcome, and usage locally. See the [M7 spec](../spec.md) and [ATS M7](../../../docs/spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] `thras run --delegate` can run one foreground explorer; ordinary runs, chat, and M6 workflows do not expose delegation or start children implicitly. The parent waits for the result.
- [ ] The child uses the same agent loop and the exact pinned provider, account, and model. Its fresh prompt contains only the assignment and selected context, not the parent transcript or approval decisions. It cannot delegate.
- [ ] The Tool Broker allows only authorized workspace reads for this first slice, including when the model requests an unadvertised tool. Denied requests cause no writes, launches, or connections. Child Code Mode remains unavailable until 05.
- [ ] The child stops at three model requests, six tool calls, or 45 seconds. Respect the parent route's input ceiling and use a smaller output cap where supported; label the ChatGPT plan limit as local, not provider-enforced.
- [ ] The parent gets a bounded result with evidence links. `thras delegate status SESSION_ID` shows parent/child lineage, scope, outcome, and per-request reported usage without contacting the provider. Missing usage or trustworthy pricing is unknown, not zero.
- [ ] A scripted production CLI test verifies opt-in, fresh context, route, scope, bounds, and offline status (M7-AC-01, 02, 04).
