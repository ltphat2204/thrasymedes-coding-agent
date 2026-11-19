# 02: Stream a read-only `thras run` session

**What to build:** A developer can ask `thras run` a question about a trusted disposable workspace and watch a Go-native turn stream it to completion. One configured OpenAI Responses account can request a workspace read through the Tool Broker and use the result in its answer.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Stream text and typed JSONL events; offer valid JSON as a structured result. Report the final status and session ID. Keep warnings out of machine-readable output.
- [x] A scripted Responses endpoint drives the real streaming and function-call round trip through CLI tests. No test endpoint override ships in the CLI, and neither Node nor another coding agent is needed to start it.
- [x] Missing credentials, invalid models, and unsupported provider capabilities fail clearly without switching accounts. Provider credentials are not in prompts or session records.
- [x] The Tool Broker validates read requests, rejects workspace escapes (including symlinks) and Git metadata, and limits output. Bound the turn so repeated tool calls cannot run indefinitely.
- [x] The CLI writes a private, versioned JSONL session recording ordered messages, tool starts and results, and available usage. Cancelling an in-flight provider request records a stopped turn and prevents later tool calls.

[Parent spec](../spec.md) · Supports M0-AC-02 and M0-AC-03.

## Comments

Resolved by `00e0a22` with review fixes through `cb0f34c`. See [integration verification](../../../evals/bug-04/m0-evidence.md).
