# Isolate internal benchmark grading from the coding agent

Status: Accepted.

An approved project check can run outside the Code Mode sandbox, so placing a grader beside a disposable checkout does not make it hidden. M8 uses a maintainer runner outside the production CLI and an OS-enforced boundary: run the CLI and its project processes under a dedicated macOS account that cannot read the maintainer's graders, reference fixes, or private holdout manifest. Use a VM if accounts cannot enforce separation. Verify separation with inert files before any live attempt, and give the agent only the current task inputs, never hidden grading feedback.

This keeps results independent without adding an evaluator or changing approvals in the shipped CLI. See the [M8 milestone](../milestones/0009-internal-benchmark.md) and [ATS runner contract](../spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts).
