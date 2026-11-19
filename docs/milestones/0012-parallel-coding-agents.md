# M10+ — Explicit target C: parallel coding agents

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m10--explicit-target-c-parallel-coding-agents)

## Scope

- Independent writing agents in isolated worktrees, bounded task DAG scheduler, integration/conflict queue, review of each patch and combined verification. Optional managed background coding jobs with resource limits and resume semantics. Feedback-driven preference learning also evolves here.

## Acceptance criteria

- safe parallel ticket execution with scoped write ownership, explicit integration approvals and no hidden policy bypass; measured benefit over B on actual coding tasks.
