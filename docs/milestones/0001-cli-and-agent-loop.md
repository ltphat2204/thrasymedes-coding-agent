# M0 — Minimal end-to-end Go coding agent and CLI

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli) · [Working spec](../../.scratch/m0-cli-and-agent-loop/spec.md) · [Execution boundary ADR](../adr/0007-limit-m0-execution-to-configured-project-checks.md)

## Scope

- `thras run`, `thras chat`, `thras resume`, one configured OpenAI Responses account, a Go-native loop, streaming and structured output, a local JSONL session, and cancellation.
- Use trusted disposable workspaces. Broker scoped reads, edits, and one developer-configured project check. Require explicit approval for each edit and check; no model-selected shell command or OS sandbox.

## Acceptance criteria

- **M0-AC-01:** Fix the pinned BUG-04 JavaScript pagination fixture with a live OpenAI Responses model, run the approved project check, and pass the independent verifier. No Pi or Node coding-agent process.
- **M0-AC-02:** Verify through the CLI that denied and non-interactive actions have no effects, cancellation stops the active operation, and resume restores context without replaying previous tool actions. An unfinished action reports an unknown outcome and requires fresh user input.
- **M0-AC-03:** Record deterministic test results, fixture and live attempt evidence, metrics, and a failure review. Missing live evidence leaves the exit gate open.

**Status:** Passed. See [deterministic evidence](../../evals/bug-04/m0-evidence.md) and the [authorized live `gpt-6-luna` trial](../../evals/bug-04/live-chatgpt-luna-evidence.md).

See the [shared M0–M7 requirements](README.md).
