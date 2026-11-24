# Limit directory discovery to direct Tool Broker calls

Status: Accepted; implementation pending.

The first M8 live bug repair could read known workspace files but could not discover their names, so it ended without proposing an edit. Add a bounded, non-recursive directory listing for ordinary parent coding sessions in Git-backed and plain workspaces, rather than opening a shell or teaching the agent fixture-specific paths. Listing discloses names a caller has not already identified, so keep it out of Code Mode, child sessions, and pinned reviews; rooted path validation, Git metadata exclusions, and all existing write and execution approvals still apply.

[Tool Broker decision](0002-broker-all-tool-execution.md) · [Git approval boundary](0013-enforce-git-approvals-from-task-start.md) · [PRD](../spec/0001-go-coding-harness/prd.md#delivery-and-success-criteria) · [M8 milestone](../milestones/0009-internal-benchmark.md) · [Tool behavior](../spec/0001-go-coding-harness/fsd.md#m8-bounded-directory-discovery)
