# M4 deterministic gate evidence — TS-01

**Status:** Real CLI gate passed on macOS arm64 with the pinned TS-01 toolchain. No live model trial was run.

- **Harness under test for the initial gate:** M4 implementation tree based on `44b03bbb6449b7606f43cac7fc625a8c339e16d6`.
- **Environment:** 2026-11-21 UTC, macOS 26.6.2 (25G83), arm64, Go 1.25.5, Node 26.9.0, pnpm 10.22.0, TypeScript 5.8.3, `typescript-language-server` 4.4.1. The latter two were provisioned under a disposable `/tmp` prefix. No global install and no live model.
- **Fixture:** TS-01 v1, baseline `3ce51fcb1b6d7e52c44703ea330e39a706338e54`. Preparer confirmed clean Git status and passing baseline typecheck. Independent oracle controls on a disposable copy: declaration-only edit rejected; the complete manually constructed rename passed `tsc` and the exact delta check; changing only the unrelated `'formatTotal'` string in that passing candidate was rejected. This manually constructed result is **not** a CLI-produced patch.

## Real CLI gate

Reproduce the gate with the [pinned setup](README.md#run-the-macos-gate):

```sh
THRAS_TS01_TOOLCHAIN="$TOOLS" go test ./cmd/thras -run '^TestM4TS01IndependentGate$' -count=1 -v
```

Initial integrated run after the opt-in flag was wired failed in 2.01 s (Go test's reported test duration): the real LSP produced an empty definition for the aliased app import. The provider refused to continue; there were no approved edits or gate verifier run. A direct protocol probe reproduced an apparent startup race with the same pinned server: immediately after a single `didOpen`, definition returned `[]` and references only returned the declaration. A follow-up on the pristine fixture waited for the first `publishDiagnostics` notification for the opened file (0.43–0.48 s after launching the server). With no additional pause, definition then returned the declaration in `core` and references returned seven ranges across the workspace. A fresh server opened on the barrel after a declaration-only edit also published TS2305. The client now waits for a diagnostic publication for the opened document before requesting navigation, under the query deadline. The probes alone do not count as acceptance.

The rerun passed in **6.08 s** (fixture preparation included; CLI and independent verifier **4.302 s**). The six scripted provider requests produced:

- A definition from `packages/app/src/index.ts` to `packages/core/src/index.ts` at zero-based UTF-16 `[0:16, 0:27)`.
- Seven reference ranges across the three packages. The provider used five exported-name ranges for edits and left the two local alias ranges unchanged.
- TS2305 in `packages/facade/src/index.ts` after applying only the declaration edit.
- Three individually approved edits, in `packages/core/src/index.ts`, `packages/facade/src/index.ts`, and `packages/app/src/index.ts`. The external verifier reported **PASS**: exact expected delta, unchanged local alias and unrelated audit string, and TypeScript 5.8.3 typecheck passed.

## Acceptance and failure review

The M4-AC-01–05 labels below follow the implementation spec. They map to the [ATS M4 exit criteria](../../docs/spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) and the [additional must-pass tests](../../docs/spec/0001-go-coding-harness/ats.md#additional-must-pass-tests-for-platform-workspace-git-delegation-and-risk-feedback): tests 37 and 39 cover edit attribution/restore (AC-01–02), test 40 covers isolation (AC-03), the M4 Node/LSP requirement covers AC-04, and the [shared milestone evidence standard](../../docs/milestones/README.md) covers AC-05.

| Criterion | Observed evidence |
| --- | --- |
| M4-AC-01 | `TestWorkspaceCheckpointReviewAndUndo` covered attribution in dirty direct mode and exclusion of later user edits from the patch; `TestWorkspaceCheckpointChainAndAmbiguity` covered intervening same-file changes; `TestCodeModePartialFailureAndExplicitReuse` retained the approved nested edit and excluded a denied edit. |
| M4-AC-02 | `TestWorkspaceCheckpointReviewAndUndo`, `TestWorkspaceCheckpointChainAndAmbiguity`, and `TestWorkspaceInterruptedEditAndUndo` passed in a targeted rerun (9.877 s package time). The earlier run reported empty refusal output in the chain/ambiguity and interruption tests: those assertions initially read only stdout, then passed after collecting the CLI's stderr alongside stdout. |
| M4-AC-03 | `TestManagedWorktreeStartsFromCommitAndResumesOnlyFromOriginalCheckout` and `TestManagedWorktreeChatAndUnsupportedSources` passed. |
| M4-AC-04 | `TestProjectCLI*` and `TestLSP*` cover read-only discovery, opt-in, scoped and bounded results, current diagnostics, cancellation, credentials, and Code Mode exclusion. The real TS-01 CLI gate and independent verifier passed as recorded above. |
| M4-AC-05 | Fixture/toolchain metadata, oracle controls, elapsed time, observed tool outcomes, changed paths, and failure review are recorded here. |
