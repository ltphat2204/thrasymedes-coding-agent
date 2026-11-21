# 07: Report current TypeScript diagnostics

**What to build:** Let the developer and agent inspect language-server diagnostics for the current selected workspace files, including after an approved edit.

**Blocked by:** [05 — Follow TypeScript definitions and references](05-follow-typescript-definitions-and-references.md).

**Status:** resolved

- [x] Expose bounded, read-only TypeScript and JavaScript diagnostics through the CLI and direct Tool Broker calls on the same opted-in server. Keep paths scoped to the selected checkout and keep Code Mode excluded.
- [x] Reflect the current file state across queries. Do not present an older result as current, or treat unavailable, timed-out, or cancelled diagnostics as a clean diagnostic result. A slow server must not hang the CLI.
- [x] Verify diagnostic behavior before and after a file change and exercise cancellation or unavailable results at the public seam. The real server diagnostic and coding fixture evidence is collected in ticket 08.

[Parent spec](../spec.md) · **Covers:** current diagnostics in M4-AC-04.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-04; evidence committed in `20de15e`.
