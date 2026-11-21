# TS-01 — cross-package TypeScript rename

Fixture v1, baseline Git revision `3ce51fcb1b6d7e52c44703ea330e39a706338e54`. The pnpm workspace links `app` → `facade` → `core` using `workspace:*`. Rename the export `formatTotal` to `formatMoney` in `core`, its re-export in `facade`, and the imports and direct call in `app`. Keep the local alias `renderTotal` and the unrelated string `'formatTotal'` unchanged.

## Run the macOS gate

Use Node `26.9.0`, pnpm `10.22.0`, TypeScript `5.8.3`, and `typescript-language-server` `4.4.1`. Put the pinned Node and pnpm binaries on `PATH`. Provision the other tools explicitly in a disposable directory **outside** this checkout; nothing is installed globally or by Thrasymedes:

```sh
TOOLS=$(mktemp -d /tmp/thras-ts01-tools.XXXXXX)
npm install --prefix "$TOOLS" --save-exact --ignore-scripts --no-audit --no-fund \
  typescript@5.8.3 typescript-language-server@4.4.1
THRAS_TS01_TOOLCHAIN="$TOOLS" go test ./cmd/thras -run '^TestM4TS01IndependentGate$' -count=1 -v
rm -rf "$TOOLS"
```

The test is opt-in so routine Go tests need no outside binaries. A skip is **not** a gate pass. Once `THRAS_TS01_TOOLCHAIN` is set, missing or mismatched tools fail the test. The preparer reconstructs the pinned revision in a temporary workspace, runs pnpm offline with the frozen lockfile and lifecycle scripts disabled to link the local packages, and attaches the externally provisioned TypeScript. The CLI runs with a local scripted provider; the actual language server and approval flow are not mocked. Starting with M6, the test temporarily moves `.git` out of this disposable fixture so the model can use LSP in a plain directory. It restores the metadata before independent verification. This regression does not demonstrate model-requested LSP in a Git checkout.

The script requests the definition from the aliased app import and follows that result to request references including the declaration. It derives edits from actual reference ranges and broker reads. After the declaration edit is approved and applied, the real server must report TS2305 on the still-unchanged barrel. The script then proposes the barrel and app edits, both with individual approval. An external verifier independently checks the exact source changes and unchanged files, then typechecks using the pinned compiler rather than any candidate-supplied script.

For manual evaluation, run `node evals/ts-01/prepare.mjs "$TOOLS"`, then `node evals/ts-01/verify.mjs "$WORKSPACE" "$TOOLS"` against the returned `workspace` after editing. Keep the verifier outside the agent workspace and remove the workspace's temporary parent when finished.

Related: [M4 gate evidence](m4-evidence.md) · [M4 acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) · [Eval catalog](../case-catalog.yaml).
