# BUG-04 — overlapping pagination boundary

Fixture version **1** · Starting revision `7fe4d463191f3d68f929ec4194f36838888a152a`

See the [case catalog](../case-catalog.yaml), [fixture ticket](../../.scratch/m0-cli-and-agent-loop/issues/01-pin-bug-04-fixture.md), and [M0 acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli). This case needs Node.js 20+ and Git 2.29+; no package installation, provider, or `thras` invocation is needed for fixture verification. See the [M0 integration evidence](m0-evidence.md), the separate [live acceptance runbook](live-m0.md), and [M2 Code Mode evidence](m2-evidence.md).

## Reproduce the baseline

From the Thrasymedes checkout root:

```sh
case_dir="$PWD/evals/bug-04"
attempt=$(node "$case_dir/prepare.mjs")
printf '%s\n' "$attempt"
workspace=$(node -p 'JSON.parse(process.argv[1]).workspace' "$attempt")
(cd "$workspace" && node --test)
node "$case_dir/verify.mjs" "$workspace"
```

Keep the JSON with the attempt record: it gives the workspace path, starting Git revision, fixture version, and Node version. Preparation copies only the two baseline files into a new temporary directory, initializes a standalone Git repository, and checks its initial commit against the pin. For a reset, repeat preparation to make a **new** workspace; it doesn't overwrite the old workspace or the fixture. Remove disposable directories when no longer needed.

The project check should exit **1**: page 2 returns `['blue', 'coral']` instead of `['coral', 'denim']`. The verifier should also exit **1**, reporting a repeated item across pages.

## Verify a candidate

Edit only `pagination.cjs` in the disposable workspace, leaving the project check untouched. From outside that workspace, run:

```sh
(cd "$workspace" && node --test)
node "$case_dir/verify.mjs" "$workspace"
git -C "$workspace" diff HEAD -- pagination.cjs
```

Success means both checks exit **0** and the verifier prints `BUG-04 verifier: PASS`. The verifier imports the candidate's public `paginate` function without using the project check. It checks page sizes and ordering across empty inputs, full and partial pages, and requests beyond the end. It detects overlaps without rejecting repeated values already in the input. It compares the on-disk tree with the evaluator's baseline: no added paths (including hidden files), deletions, symlinks, or executable bits, and only `pagination.cjs` may differ. The workspace's `.git` directory is not part of the patch scope. Review the actual diff as well; the verifier is not a code review or a sandbox.

Run only code you trust: both checks execute candidate JavaScript with your user privileges. Keep the evaluator checkout (including `verify.mjs` and `reference.patch`) outside the workspace given to the agent. Do not share verifier output with the agent during the attempt.

To check the evaluator against a known fix, make a **separate** workspace using `prepare.mjs`, apply `git -C "$workspace" apply "$case_dir/reference.patch"` to that copy, then run both checks again. Do not apply the reference patch to a workspace intended for an agent attempt. Run all local regressions with `node --test evals/bug-04/regression.test.mjs` from the Thrasymedes checkout root.

## Deterministic evidence (ticket 01)

Local smoke run: macOS arm64, Node `v26.9.0`, Git `2.50.1` (Apple Git-155), fixture v1 at the revision above. No submodules, lockfile, package manager, LSP, or provider was used.

| Starting state / candidate | Project check | Independent verifier | Changed paths |
|---|---|---|---|
| Pinned baseline | Exit 1; 1 passed, 1 failed (0.09 s) | Exit 1; duplicate `item-0` on page 2 with size 1 (0.04 s) | None |
| Reference fix | Exit 0; 2 passed (0.09 s) | Exit 0; PASS (0.04 s) | `pagination.cjs` |

Seven regression tests passed (2.48 s wall time). They confirmed that a fresh workspace reproduces the failure without altering a prior copy. They also rejected candidates that passed the project check but changed its test file, added a hidden path, moved an item across a page boundary, or removed an existing repeated value. Test-first checks caught a missing verifier and, later, a behavior-only verifier that accepted an unrelated test edit.

Failure review: the pinned baseline failed for the intended pagination overlap (`incorrect_code`), not a setup error. The reference patch changes only the page start offset and passes both checks. No model calls, agent tool calls, approvals, or provider charges occurred; provider-reported usage is not applicable. This is local fixture evidence only: live acceptance remains open for [ticket 06](../../.scratch/m0-cli-and-agent-loop/issues/06-verify-live-bug-04.md).
