# 12: Verify macOS tools and workspace safety

**What to build:** Make the macOS tool and workspace reliability checks independently reproducible, with evidence of the backend that actually ran. See the [M8 spec](../spec.md).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Map SYS-CODE-01–04, SYS-LSP-01, and SYS-WS-01–03 to named tests, required setup, and observable assertions. Reuse current tests where sufficient and add only missing coverage.
- [ ] Observe actual verified Code Mode isolation, safe fallback, nested authorization and the real approval deadline. Run the pinned real TypeScript language server in an eligible profile and verify unavailable, stale, or cancelled process behavior without forged results.
- [ ] Independently verify worktree isolation, preservation of existing user changes, and conflict-aware undo. Preserve test and trace evidence, including macOS and toolchain provenance. A skipped required path is not a pass (M8-AC-02).
