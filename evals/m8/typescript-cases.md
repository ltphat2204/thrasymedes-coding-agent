# M8 TypeScript fixtures

Tickets 06 and 15 · Fixture version `1` except TS-04 at `2` · Scripted offline calibration for M8-AC-01 ([runner and data contracts](../../docs/spec/0001-go-coding-harness/ats.md#212-eval-runner-and-data-contracts)). These are inputs to M8-AC-03 ([matched comparison](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation)), not live results.

| Case | Profile | Task and independent check | Allowed changes | Pinned start |
| --- | --- | --- | --- | --- |
| [TS-01](../ts-01/README.md) | Plain | Rename across a pnpm workspace; the existing oracle checks the exact symbol-only diff, preserved alias and audit literal, and typechecks. The existing macOS CLI gate separately checks real model-requested LSP. | `packages/{core,facade,app}/src/index.ts` | `3ce51fcb1b6d7e52c44703ea330e39a706338e54` |
| TS-02 | Git | Fix the reducer's discriminated union. A project build and runtime callers cover all three branches. Adding a test-only fourth action must make the exhaustive check fail at compile time. | `packages/app/src/index.ts` | `f72bf32ecfc79c64c5ee76953b6cd4df257856a1` |
| TS-03 | Git | Preserve a mapper's generic return types. Independent exact-type assertions cover primitive and structured results inferred from readonly inputs; runtime callers cover order and empty input. | `packages/contracts/src/index.ts` | `338dddfce797e1d133c9e5416011d89af635d4cb` |
| TS-04 | Git | Restore the app's `@stock/contracts` type-only alias. `tsc --build` must resolve it against the referenced package; configuration outside `paths` stays fixed and runtime stock calculations remain unchanged. No installation commands run. | `packages/app/tsconfig.json` | `3a63c8b4d5e6495182c452dc56811973a4bad801` |
| TS-05 | Git | Rename the exported interface through a barrel, implementation, and caller. The pinned language server must return all six reference locations; independent type and runtime callers also check the public name, quote behavior, and unchanged audit literal. | `packages/contracts/src/index.ts`, `packages/app/src/{public,adapter,index}.ts` | `33f2b599a076bd954249529d9d2c20074ae48d12` |

TS-02–05 use [two-project fixtures](typescript-fixtures.mjs) and a [separate oracle](typescript-oracle.mjs). The compiler, LSP references for TS-05, and private type/runtime callers run on a fresh evaluator-side copy, not as model-requested tools. No extra plain workspaces are needed. Only fixture inputs are materialized in the CLI workspace. The scripted replacements and check code are for offline calibration, not private live grading. This run does not prove OS-level isolation for live work. Do not use TS-02–05 to tune the harness; the [holdout runbook](README.md#seal-a-fresh-private-holdout) still applies.

## Run on macOS

Use Node `26.9.0`, pnpm `10.22.0`, TypeScript `5.8.3`, and TypeScript Language Server `4.4.1` from the [external TS-01 toolchain](../ts-01/README.md), plus Git and system Expect. TS-01's existing setup installs workspace links offline with pnpm; TS-02–05 have no installs.

```sh
build_dir=$(mktemp -d)
go build -o "$build_dir/thras" ./cmd/thras
evidence=$(mktemp -d)
node evals/m8/run-smoke-offline.mjs --typescript "$build_dir/thras" "$TOOLS" "$evidence"
THRAS_M8_BINARY="$build_dir/thras" THRAS_TS01_TOOLCHAIN="$TOOLS" \
  node --test evals/m8/typescript.test.mjs
```

Require five baseline rejections, five accepted references, and five independently accepted CLI candidates. Each `offline-typescript:<case>` resolves to the private `<case>/attempt.json` and its trace, durable approvals and edits, workspace scope check, and hashed `candidate.patch`. TS-04 permits direct `read_file` and supported `list_directory` inspection plus one durably approved edit. Any other tool request, including a refused attempt to run an install, invalidates an otherwise passing result. The independent compiler and patch-scope checks still apply. The frozen schedule binds the runner, fixtures, oracles, binary, and contents of both installed TypeScript packages; reuse the original inputs when continuing. Neither the smoke roster nor the holdout changes.

## Ticket 15 — TS-05 v2 candidate

The original `--typescript` calibration still uses TS-05 v1. The separate `--matched-fixtures` mode qualifies TS-05 v2 on the published M7 and pinned M8 builds; see the [route and evidence](signoff-comparability.md#versioned-candidate-qualification). It retains the same rename and independent real-LSP oracle, and additionally checks that the new application wiring stays intact. It is not a replacement for the original receipts or a frozen signoff input.

## Ticket 15 — TS-04 v2 evidence

All five TypeScript cases passed the offline CLI tests on the pinned M8 binary. In separate TS-04-only probes using the same offline runner and grader, reading before the approved edit passed on M7; reading and listing before the approved edit passed on M8. An inert install request was refused and the attempt was rejected despite a passing compiler. Denying the edit left the baseline unchanged and failed the attempt. A patch touching a second file failed the scope check before running the compiler oracle. No install was attempted by a project process.

Owner-only evidence: `~/.thras-m8-ticket15-remediation.BRuP61/guard-probes.DqrUlG/ts04-guard-checks.sha256` (SHA-256 `3ada3c347fb88fe62d3b937f83ac04c164e65937359ef0d0eb0a251d8a482821`). The index binds the probe variants, attempt records and journals. These are offline test variants, not frozen signoff inputs.

## Historical v1 result — ticket 06

- **5/5** baselines rejected, **5/5** references accepted, **5/5** scripted CLI candidates passed independently. Ten edits were approved and durably applied, with no unknown edits. The tests also reject a widened TS-03 signature, a retained TS-05 legacy export, and resume after standard-library declaration drift.
- macOS 26.6.2 arm64, Go 1.25.5. CLI source `7d122502408ab540fde39acfec6c38ad833abb53` (this ticket only changes the evaluator); binary SHA-256 `cdb61767081c0afd13b3110850143ac08847a21582e64caf9251c0e7f6b00ad2`.
- Private batch reference `thras-m8-ticket06.NsNOOk/verified-evidence`; frozen schedule SHA-256 `13c632ec1798474f673556ae76d3df8f1f4b6b129c816ac73e85a2999c6f5d24`. No raw evidence is published.
