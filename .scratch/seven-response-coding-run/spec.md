# Opt-in seven-response coding run

Status: ready-for-agent · Revision: 1.0

## Problem Statement

A cross-package change can reach the six-response limit after the model has already proposed the last necessary edit. The CLI correctly refuses to dispatch work whose result cannot be returned to the model, leaving a partial change. In the public TS-01 experiment, the LSP-first prompt plus one extra response finished the exact rename twice. That is evidence for a bounded opt-in, not for raising every task's budget.

## Solution

Let the operator give a one-shot direct coding run exactly seven coding model responses. The default and other task types retain their existing limits. Keep the last-round dispatch guard, deadline, tool budget and all approval boundaries. Use the [follow-up evidence](../../evals/m8/diagnostic-round.md#separate-follow-up-seven-response-ts-01-experiment) when deciding whether to opt in.

## User Stories

1. As a CLI operator, I want to opt into one more response for a task spanning multiple files, so the CLI can return the last edit's result to the model.
2. As a CLI operator, I want ordinary runs to stay at six, so my existing budget does not silently change.
3. As a workspace owner, I want every proposed edit to keep its existing approval and scope checks even when the response budget increases.
4. As a reviewer, I want the override visible in the task trace, so I can match an experiment or pilot receipt to its actual configuration.
5. As a pilot owner, I want to distinguish a useful experiment from signoff on the intended binary, so I do not invite a pilot on mismatched safety evidence.

## Implementation Decisions

- The one-shot CLI accepts `--model-rounds 7` with `--workflow direct`, without delegation. Other override values and incompatible command combinations are rejected before provider setup. No automatic file-count heuristic and no persisted setting.
- Apply the override only to the foreground coding turn; leave planning, delegated child turns, chat and resume limits alone. Keep the same model route, time limit, tool budget, workspace checks, per-edit approvals, and no dispatch from a final response if there is no response left to receive the result.
- Record the explicit override in the task-start event. A higher limit does not mean the model will use all seven responses or that a result is correct.
- Preserve the historical six-response M8 diagnostic outcomes and separate follow-up. Do not carry experimental receipts over to the intended binary without checking build and profile compatibility.

## Testing Decisions

- Use the existing production CLI integration seam with a deterministic provider. Verify the default six-response and opt-in seven-response cases by counting provider requests and tool starts; the last response's tool calls are not dispatched at either limit.
- Verify invalid option combinations fail before provider setup and retain the existing workspace/approval regressions. No live inference is required to implement or verify the flag.

## Out of Scope

Global default changes, arbitrary budgets, automatic escalation, approval batching, new live runs, and changing the M8 pilot criteria.

## Further Notes

See the [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) for the remaining pilot gate and [ADR 0021](../../docs/adr/0021-opt-in-to-a-seventh-coding-response.md) for the decision.
