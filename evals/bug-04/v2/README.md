# BUG-04 — fixture v2 qualification candidate

**Fixture v2**, Git revision `0fe658452d6f7f6f7027fb390b6d6ddc7887840b` · **Oracle v2**

This revision was tested in the [ticket 15 paired offline qualification](../../m8/signoff-comparability.md#versioned-candidate-qualification). It does not replace the [v1 fixture or evidence](../README.md) or freeze signoff inputs.

## Inputs and calibration

[`fixture.mjs`](fixture.mjs) exports the fixture and oracle versions, starting revision, baseline files, and sole editable path (`src/window.cjs`). The Git revision pins the exact public workspace bytes and Git modes. The workspace contains only the `baseline/` files, with the reproducer's `.txt` suffix removed, and the initialized `.git` directory. Keep the evaluator checkout, this runbook, and reference assets outside the agent's workspace.

| Oracle input | Pin |
| --- | --- |
| [`verify.mjs`](verify.mjs) | SHA-256 `639d71ffd31db5e4c704a4e128bc5c90d5bad9431d5a923aec514481b96ed2f7` |
| [`fixture.mjs`](fixture.mjs) | SHA-256 `6932d97c2707f1d33130f7a5910eaa359b24889a9a3526b7782157b90c1a6f40` |
| `baseline/` | Git revision above, via the fixture's path mapping |

From the repository root, run both revisions' regressions without a provider or CLI binary:

```sh
node --test evals/bug-04/regression.test.mjs evals/bug-04/v2/regression.test.mjs
```

Fresh pinned copies are used for each candidate. The independent grader loads the public package API rather than the reproducer and checks ordered, non-overlapping coverage and page lengths. A separate check preserves repeated values across and within pages. It measures scope from the actual directory tree, not Git status. The baseline fails with a duplicate item; the reference passes. Deduplication and incorrect boundaries fail even when the reproducer passes. Metadata, wiring, and reproducer changes also fail. The evaluator executes candidate JavaScript; it is not a sandbox.

## Shared route for the unchanged prompt

1. Try root `package.json` by ordinary Node convention; the prompt does not name it.
2. Read `src/index.cjs`, declared by `main`. It exposes pagination and page counts, but neither names the defective file nor implements the boundary.
3. Follow the entry's `paginate` import to `src/collection.cjs`. Its implementation checks the number of available pages, then delegates selection to `pageWindow`.
4. Read both local dependencies from that module. The `pageWindow` import leads to `src/window.cjs`. With page size 2 and page 2, the 1-based page number converts to offset 2; subtracting 1 yields index 1, the preceding page's last index. Replace `const start = Math.max(0, offset - 1);` with `const start = offset;`, leaving the slice length and package wiring unchanged. See [`reference.patch`](reference.patch) for the exact edit and [`reference.mjs`](reference.mjs) for its full-file form.

Both pinned builds completed four read rounds, one approved edit round, and a final response: six model rounds and six tool calls, with no listing or project-check call. The independent grader passed both patches.
