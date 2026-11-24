# 23: Complete macOS tool and workspace reliability evidence

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Retain inspectable final-build evidence for Code Mode, LSP, and workspace protections, including the real Code Mode approval deadline.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map the four `SYS-CODE-*`, three `SYS-WS-*`, and `SYS-LSP-01` cases to named assertions, macOS setup, revisions, executable digests, and trace references.
- [ ] Cover actual Code Mode isolation, safe fallback, bounded results, cancellation and partial outcomes, and the real 60-second approval deadline. Verify the required workspace restore, changed-work preservation, and managed worktree boundaries.
- [ ] Reuse the pinned production LSP navigation and unavailable-server traces; add evidence for still-missing assertions, including stale diagnostics and cancellation/process lifecycle. Identify any instrumented variants and do not count named-test logs as product traces.
- [ ] Retain owner-only evidence and record failed or missing assertions as blockers. Do not use live inference or private qualification inputs.
