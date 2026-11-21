# 06: Inspect hover and symbols

**What to build:** Let the developer and agent inspect hover information, document symbols, and workspace symbols without leaving the coding session or scanning every file manually.

**Blocked by:** [05 — Follow TypeScript definitions and references](05-follow-typescript-definitions-and-references.md).

**Status:** resolved

- [x] Expose hover, document symbols and workspace symbols through the same CLI and direct Tool Broker surfaces. Reuse the opted-in client, coordinate conventions, and selected checkout.
- [x] Keep results within the existing bounds and checkout scope. Handle no match or unavailable LSP without starting a server implicitly, broadening Code Mode, or affecting ordinary file tools.
- [x] Exercise the three operations through the public surfaces, including workspace symbol search across packages, with fixtures that verify content and locations rather than private protocol layout.

[Parent spec](../spec.md) · **Covers:** hover and document/workspace symbol scope in SR-05 and M4-AC-04.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-04; evidence committed in `20de15e`.
