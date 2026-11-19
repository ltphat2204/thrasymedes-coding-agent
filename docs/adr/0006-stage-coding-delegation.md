# Stage coding delegation before parallel writes

Ship fresh-context, bounded child sessions with parallel read-only work and one writer per workspace in the initial core. Defer parallel writing to isolated worktrees with reviewed integration so the core can prove its ownership and approval model before taking on merge coordination.

[Source proposal](../spec/0001-go-coding-harness/rfc.md)
