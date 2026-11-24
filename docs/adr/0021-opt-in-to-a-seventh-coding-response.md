# Opt into a seventh coding response

**Status:** Accepted.

In the [TS-01 follow-up](../../evals/m8/diagnostic-round.md#separate-follow-up-seven-response-ts-01-experiment), the extra response let the CLI apply the last individually approved edit and return its result to the model; both runs passed independent grading. Keep six as the default and allow an explicit seventh response in a non-delegated direct one-shot run only. The override does not persist or change the deadline, tool budget, provider route, approval rules or final-response dispatch guard. This avoids raising the default on evidence from one fixture and does not change the [M8 pilot gate](../milestones/0009-internal-benchmark.md).

See [PR-01](../spec/0001-go-coding-harness/prd.md#product-requirements), [SR-01](../spec/0001-go-coding-harness/srs.md#sr-01), and the [acceptance checks](../spec/0001-go-coding-harness/ats.md#seven-response-opt-in).
