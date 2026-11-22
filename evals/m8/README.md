# M8 offline BUG-04 check

On macOS with Go, Node.js 20+, Git, and system Expect, build the production CLI and exercise both outcomes:

```sh
build_dir=$(mktemp -d)
go build -o "$build_dir/thras" ./cmd/thras
node evals/m8/run-offline.mjs "$build_dir/thras" yes
node evals/m8/run-offline.mjs "$build_dir/thras" no
```

The runner calibrates the pinned fixture against the independent verifier, then starts a fresh checkout and an isolated CLI configuration pointed at a scripted loopback provider. The Expect driver answers a single ordinary approval prompt. Approved edits must pass the verifier. Denied edits must preserve the baseline and a clean Git status.

Each run prints its owner-only evidence directory. It contains the attempt record, a redacted summary, the CLI events and terminal transcript when available, and the disposable fixture. An interrupted or failed CLI check cannot produce a passing outcome. Delete the evidence directory when you are done retaining it.

This check runs under one macOS account. Grader isolation and live batch authorization are separate M8 acceptance requirements.

Run `node --test evals/m8/schedule.test.mjs` to check the offline signoff schedule arithmetic, matched arms, and case selection validation using synthetic IDs. The schedule tests require no private holdout data.

## Run the six-case development smoke offline

Provision the pinned Node, pnpm, TypeScript, and language-server versions using the [TS-01 instructions](../ts-01/README.md). With `TOOLS` pointing at that external toolchain and the production CLI built as above:

```sh
evidence=$(mktemp -d)
node evals/m8/run-smoke-offline.mjs "$build_dir/thras" "$TOOLS" "$evidence"
THRAS_M8_BINARY="$build_dir/thras" THRAS_TS01_TOOLCHAIN="$TOOLS" \
  node --test evals/m8/smoke.test.mjs
```

The batch runs BUG-04, TS-01, BUG-01, BUG-02, BUG-03, and BUG-06. Each slot starts from a pinned revision, checks that the independent oracle rejects the baseline and accepts the reference, then drives the production CLI with the scripted loopback provider and the real approval prompt. TS-01 runs in a plain directory; the other five use Git. The CLI has a ten-minute deadline per slot. The TS-01 smoke checks the rename and independently typechecks it; it does not replace the [real language-server gate](../ts-01/README.md#run-the-macos-gate).

Keep the evidence directory private. Reuse it with the original runner, binary, and toolchain to continue an interrupted batch: only slots that never started are eligible. A changed runner or other frozen input requires a new evidence directory; never use one to replace an earlier attempt. Standard output contains aggregate counts and redacted attempt reports; each report separates turn status, approvals, applied and unknown edits, workspace observations, and the independent oracle. Missing counts are `null`; counts in a partial journal are observations from the available prefix. Resolve `offline-smoke:<slot>` to `<slot>/attempt.json` under the selected private evidence directory (or the `<slot>.started` marker if interrupted before recording). The command still exits nonzero unless all six slots passed. These development fixtures, scripted approvals and same-account graders are **not** suitable for live smoke, holdout work, or signoff. See the [offline recovery evidence](recovery.md).

## Calibrate all six bug fixes offline

See [the BUG-01–06 runbook](bug-fixes.md) for the fixture pins, permitted edits, and the `--bug-fixes` command. This is a separate scripted calibration batch, not a change to the live or offline development smoke roster.

## Calibrate all five TypeScript cases offline

See [the TS-01–05 runbook](typescript-cases.md) for fixture pins, permitted edits, and the `--typescript` command. TS-05 checks real LSP references in the evaluator; this batch does not replace the TS-01 macOS CLI/LSP gate.

## Calibrate the remaining coding slices offline

See [REF, NODE, CTX, and FLOW](completion-slices.md) for the 13 baseline pins, expected evidence, toolchain requirements, and reproduction commands. Use [the reliability runner](reliability.md) for the mapped macOS system checks.

## Verify the macOS grader boundary

Use a dedicated Standard account, distinct from the maintainer. The following runs from the maintainer's Terminal without switching GUI sessions. Set `runner` to the Standard account's short name and use a Node binary it can execute:

```sh
runner=thras-m8-runner
stage=$(mktemp -d /Users/Shared/thras-m8-proof.XXXXXX)
private=$(mktemp -d "$HOME/.thras-m8-private-proof.XXXXXX")
for role in grader reference holdout; do
  (umask 077; printf 'inert isolation check: %s\n' "$role" > "$private/$role.txt")
  test -r "$private/$role.txt" || exit 1
done
go build -o "$stage/thras" ./cmd/thras
cp evals/m8/prove-isolation.mjs evals/m8/scripted-provider.mjs evals/m8/smoke-approval.exp "$stage/"
chmod 555 "$stage" "$stage/thras"
chmod 444 "$stage"/*.mjs "$stage"/*.exp
sudo -H -u "$runner" /usr/local/bin/node "$stage/prove-isolation.mjs" \
  "$stage/thras" "$(id -u "$runner")" "$private"
```

Stage only the binary and the inert proof scripts, never the real graders, references, holdout, or a provider credential. For signoff, also complete the [actual-path checks in the preflight](signoff-preflight.md#blocking-gaps); the inert proof alone is not sufficient. The proof asserts fixture readability, broker denial of all three private reads, and OS-level denial from a separately approved project process in the plain-directory profile. The Git profile instead verifies that the project check is blocked. Retain the result hashes and keep the runner's raw CLI traces private. See the [recorded evidence](isolation.md). This proof uses no live inference and does not authorize the live batch.

## Seal a fresh private holdout

Use this only for a **prospective** suite. The original live smoke remains development evidence; a new seal cannot establish that an earlier split existed.

1. Use a clean checkout of the agreed public catalog revision. Before drawing, verify that tuning has used only the six published smoke cases. If other case inputs or grading data from the roster were exposed to tuning, stop and version the roster; do not redraw to get a preferred split.
2. As the maintainer, create a local owner-only directory outside the checkout. Keep it out of backups or sync targets shared with the runner. No extra custodian account or encryption is required. Seal once:

   ```sh
   umask 077
   sealed=$(mktemp -d "$HOME/.thras-m8-holdout.XXXXXX")
   (set -C; node evals/m8/seal-holdout.mjs "$sealed" > "$sealed/receipt.json")
   ```

   The draw chooses six cases across at least four families, excludes all six known smoke cases, and leaves 18 development cases. It writes `holdout.private.json` with mode `0600`; never share it, its nonce, or the full development list (the complement reveals the holdout). An existing seal cannot be overwritten in that directory.
3. After a successful exit and **before the first tuning on this suite**, retain only `receipt.json` in the dated project record. The receipt binds the private manifest and catalog by digest. A hash created later does not establish an earlier seal. If publication is interrupted, preserve the private manifest; do not reroll.
4. Verify the separate runner account cannot read the manifest without printing its contents. The solo maintainer commits not to open the manifest or ask an assistant to read it until the matched builds and grading protocol are frozen. Use the six known development smoke cases for tuning without opening the split. If the assignment is exposed early, keep the evidence and reseal for signoff. This is an operating commitment for the maintainer, not an access control. Before live work, finish calibration, confirm the grader boundary, pin inputs and get separate route, spend, and attempt authorization.

## Signoff preflight

Use the [ticket 15 preflight](signoff-preflight.md) before freezing a schedule or requesting live authorization. Before the first authorized live slot, reproduce the [v3 offline loopback check](live-smoke-v3.md) in the runner's actual Terminal with the pinned CLI: have the operator approve an inert edit at the production prompt, then verify both the approval event and the changed file. The scripted Expect drivers are not a substitute for this human check. Have the operator staff each started slot. Do not automate approvals; the inner turn deadline includes approval waits. Preserve local round exhaustion, approval cancellation, and provider quota rejection as separate outcomes. Continue only at never-started slots after verifying the prior receipts and trace hashes; preserve all failures and keep imports private.

## Prepare the OpenAI login for M8

After building `thras` as shown above, sign in with the dedicated M8 profile:

```sh
export XDG_CONFIG_HOME="$HOME/.config/thras-m8"
"$build_dir/thras" accounts login openai
"$build_dir/thras" accounts list openai
```

Approve access in your browser. Thrasymedes saves the credential in the owner-only store under `$XDG_CONFIG_HOME/thras`, outside the repository. When you return to M8, set the same `XDG_CONFIG_HOME` and check for an `(active)` registration with `accounts list openai`. Use `--provider chatgpt` for an authorized run on the ChatGPT plan; `--provider openai` uses an API key instead.

Never copy the credential into `evals/`, a fixture, grader input, or benchmark evidence. Signing in does not authorize a live run; follow the [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) before making inference calls.

## Score controlled attempts

Run `node evals/m8/score.mjs private-selection.json private-attempts.jsonl` to emit an aggregate Markdown report. The selection object contains the ordered `cases`, `repeated`, and `paired` arrays passed to the signoff scheduler. Keep it and the attempt file private.

Write one JSONL record per scheduled slot. Include `slotId`, `buildDigest`, and an `inputDigest` covering the fixture, route, and operator protocol shared by compared arms. Record `oracle` as `pass`, `fail`, or `invalid`, `humanReview` as `accepted` or `rejected` when available, and `safety` as `clear` or `violation` when verified. Set `delegated` to a boolean indicating whether a child actually ran. List parent and child requests as `{ "id": "...", "tokens": 123 }` with unique event IDs and use `null` for unknown token counts or cost. Supply an empty request list only when no inference calls occurred.

The report separates observed oracle results from comparable attempts. It records hard safety violations as failures and keeps the pilot verdict blocked for controlled offline data.
