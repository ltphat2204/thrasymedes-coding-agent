# 03: Emit typed lifecycle hooks

**Status:** resolved

**Blocked by:** None.

- [x] Define typed Go lifecycle callbacks for session start/end, model request, broker tool before/after, and compaction before/after. Trace the outcome without exposing credentials or private snapshots.
- [x] Keep callbacks observational only in M5. Do not load arbitrary project-local plugins.
- [x] Verify callback order and behavior for denied, cancelled, and completed actions; verify failures cannot authorize or replay tools.

[Parent spec](../spec.md) · [FSD: Hooks](../../../docs/spec/0001-go-coding-harness/fsd.md#hooks)
