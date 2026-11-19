# Use direct and isolated workspaces

Default to direct edits with recoverable checkpoints for routine work. Use managed Git worktrees for higher-risk and multi-ticket work, with an explicit workspace override. This preserves a low-friction default while providing separation for work that needs isolation.

[Source proposal](../spec/0001-go-coding-harness/rfc.md)
