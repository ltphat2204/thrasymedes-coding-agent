# Enforce Git approvals from task start

M6 applies the Git approval boundary before any model tool runs in a Git-backed task, in both direct checkouts and managed worktrees. Starting protection at `git propose` would leave earlier actions outside it. A model-requested project check, language server, or MCP call runs only if the broker can enforce the applicable boundary; an ordinary approval or an MCP inventory grant is not proof of confinement. If enforcement cannot be verified, refuse the operation before launch or connection and explain that the developer can run it outside the managed task. Plain-directory tasks retain their existing tool rules and cannot make Git proposals.

Keep the unit of Git history aligned with the fresh implementation session: one reviewed ticket per commit. In a Git-backed multi-ticket workflow, pause before another ticket writes until the preceding ticket's edits have been committed with explicit approval. This avoids attributing a combined change to separate sessions after their edits overlap. A later push can publish multiple approved commits, but push and PR creation each require their own reviewed proposal.

[PR-07](../spec/0001-go-coding-harness/prd.md#product-requirements) · [M6 milestone](../milestones/0007-workflow-and-git-approvals.md) · [ADR-0005: Git approvals](0005-gate-git-actions-on-reviewed-proposals.md)
