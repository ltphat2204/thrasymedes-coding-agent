# 03: Complete a brokered coding turn on the ChatGPT plan

**What to build:** A developer can run a coding turn on the ChatGPT plan using the same Tool Broker and approval rules as M0. The selected model receives tool results and completes the turn without switching billing paths.

**Blocked by:** [01 — Run a chosen ChatGPT model without an API key](01-run-a-chosen-chatgpt-model.md).

**Status:** ready-for-agent

- [ ] In a scripted CLI run, complete a Responses tool-call/result round trip on the same model route using the preview request and continuation contract.
- [ ] The Tool Broker alone can apply an edit or run the developer-configured project check. Denied approvals and incomplete calls have no effects; interruption cannot replay an earlier tool.
- [ ] Unsupported tool calling fails a separate opt-in capability probe or coding preflight. Listing a model does not claim capability or perform a probe.
- [ ] An in-stream plan-limit error is not a completion. Report it without using an API key, another account, or another endpoint. Show provider-reported usage when available and mark unreported quota `unknown`.

[Parent spec](../spec.md) · Covers the plan-side behavior of M1-AC-01 through M1-AC-03.
