# 02: Protect Git-backed tasks from startup

**What to build:** Start every Git-backed task with the Git approval boundary in force. Explain when model-requested tools are unavailable because the Tool Broker cannot enforce that boundary.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Before any proposal exists, both a direct checkout and a managed worktree refuse unconfined model-requested project checks, language servers, and MCP calls before launch or connection.
- [ ] Direct and nested requests cannot bypass the boundary. An ordinary check approval or an existing MCP inventory grant does not establish confinement.
- [ ] Ordinary brokered reads and approved edits still work. A refusal explains the restriction and that the developer can verify independently.
- [ ] Plain-directory tasks retain their existing tool behavior and do not acquire Git authority. Tests observe actual launch or connection counters rather than trusting an error message alone.

**Source:** [M6 spec](../spec.md) · [Git boundary decision](../../../docs/adr/0013-enforce-git-approvals-from-task-start.md) · M6-AC-05
