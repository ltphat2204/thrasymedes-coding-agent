# 05: Follow TypeScript definitions and references

**What to build:** Let the developer and agent navigate TypeScript and JavaScript definitions and references across packages using an explicitly trusted installed language server.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] Require `--enable-lsp` on each `run`, `chat`, `resume`, or standalone `thras lsp` invocation that launches the server. A previous opt-in, repository setting, or model call cannot grant it. Disabled or unavailable LSP leaves ordinary file tools usable.
- [x] Resolve the installed `typescript-language-server` through trusted paths outside the checkout, use project TypeScript when available, and launch without provider credentials or automatic installs. Make clear that enabling LSP trusts the toolchain and is not sandboxing.
- [x] Expose read-only definitions and references through the CLI and direct Tool Broker calls. Both use the selected checkout, workspace-relative paths, and zero-based UTF-16 positions. Do not expose LSP in Code Mode or allow arbitrary server-triggered commands.
- [x] Bound requests and results, support cancellation, clean up the process, and do not return locations outside the selected checkout. Test opt-in, missing server, direct broker and CLI results, and process lifecycle; the real pinned cross-package acceptance run belongs to ticket 08.

[Parent spec](../spec.md) · **Covers:** LSP opt-in, lifecycle, definitions and references in M4-AC-04.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-04; evidence committed in `20de15e`.
