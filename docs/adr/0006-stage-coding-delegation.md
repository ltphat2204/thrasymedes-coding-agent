# Stage coding delegation before parallel writes

Ship fresh-context, bounded child sessions with parallel read-only work and one writer per workspace in the initial core. Defer parallel writing to isolated worktrees with reviewed integration so the core can prove its ownership and approval model before taking on merge coordination.

**M7 refinement (accepted):** Use opt-in foreground batches rather than persistent background jobs. Keep workspace write ownership across Thrasymedes processes for the whole writer run and keep change attribution in the child session rather than transferring edits to the parent. This trades some concurrency and convenience for a clear cancellation boundary and evidence that the existing review and Git approval paths can verify without reconstructing ownership.

[Source proposal](../spec/0001-go-coding-harness/rfc.md) · [M7 milestone](../milestones/0008-lightweight-delegation.md) · [Functional behavior](../spec/0001-go-coding-harness/fsd.md#144-lightweight-coding-subagents--core-b-adr-0006)
