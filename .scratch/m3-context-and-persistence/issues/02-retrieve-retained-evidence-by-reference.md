# 02: Retrieve retained evidence by reference

**What to build:** During a normal CLI turn, the model can recover a specific recorded tool result or trace from the current session without repeating the action that produced it.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Expose one read-only Tool Broker operation that takes a stable same-session reference and offset. A scripted CLI turn can retrieve retained tool-result and trace details from recorded outcomes, including when the original operation is no longer running.
- [ ] Return no more than 4 KiB per encoded result, including metadata. Provide a continuation offset when there is more retained evidence, and verify that a later page advances to the expected content.
- [ ] Reject foreign or invalid references without exposing another session. Exclude approval prompts, saved script source, opaque provider data, and whole journals. Do not present a missing result as a completed outcome.
- [ ] Prove lookup launches no process, repeats no edit or check, and does not increase capture limits. Existing local trace inspection and Tool Broker permissions are unchanged.

[Parent spec](../spec.md) · [M3 acceptance criteria](../../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) · **Covers:** lookup and isolation portions of M3-AC-03.
