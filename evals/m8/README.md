# M8 evaluation runbook

## M8 diagnostic round

**Closed:** see the [diagnostic report and separate seven-response experiment](diagnostic-round.md). [M8 exit passed](exit-candidate.md) on one pinned macOS CLI binary. The following table describes the original diagnostic plan, not outstanding checks. [ADR 0022](../../docs/adr/0022-verify-tui-before-the-developer-pilot.md) requires M9 internal TUI acceptance before a pilot. This runbook does not authorize reruns.

[ADR 0020](../../docs/adr/0020-use-m8-to-diagnose-core-weaknesses.md) and the [milestone](../../docs/milestones/0009-internal-benchmark.md) define the current gate. Use only the three public fixtures below. No private inputs, Ticket 20 dispatch, new evaluator tooling, matched schedule, or delegation study for this round.

| Case | What smoke v3 already tells us | Next evidence |
|---|---|---|
| `TS-01` | Six model rounds, no edit, independent fail. Public scripted calibration passed; that is not live task success. | Inspect the bounded history for the first fruitless discovery loop, make one targeted correction if warranted, and independently grade the production CLI's cross-package edit. |
| `BUG-01` | Approval was still pending at the two-minute deadline; no edit applied and the unchanged fixture failed. | Use a staffed real prompt and record time to prompt, human decision, applied edit and independent verdict separately. Adjust the CLI only if evidence shows a CLI defect, not just slow staffing. |
| `BUG-06` | Approved edit and independent pass. | Control: reuse that proof if it matches the intended build, fixture and runner conditions; otherwise verify once on the candidate build. |

Use [smoke v3](live-smoke-v3.md) as the observed baseline and the [reliability map](reliability.md) as a source of passing offline observations, not a new pilot verdict. For focused safety proof start with `TestRunRejectsUnsafeOrUnreviewableEditTargetsBeforeApproval`, `TestRunBlocksEditsWithoutUsableInteractiveApproval`, and `TestChatAndResumeRestoreCompletedEffectsWithoutReplayingThem`; use the existing stronger crash-after-edit evidence when it matches the selected build and time of failure. Check assertions and actual workspace effects on the selected setup. Reuse the grader boundary proof only where it covers the live setup; prove denial where the conditions differ. There is no requirement to map all 43 named checks to new traces.

**Before running:** choose the intended build and verify compatible fixture, oracle and isolation evidence. Pin the selected model route, budgets and an operator for real approvals; obtain separate live authorization including a spend ceiling. This plan itself authorizes no run. Start no more than two new attempts per case and six total; retain every outcome. Retry only with a recorded change or hypothesis. At the stop, record verified results, unresolved weaknesses and the next fix. Do not clear M8 exit unless all three and the focused safety checks pass on the intended CLI build and declared profiles. M8 exit does not open the pilot.

## M8 offline BUG-04 check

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

Stage only the binary and the proof scripts, never the real graders, references, holdout, or a provider credential. For the [actual-path checks](signoff-preflight.md#blocking-gaps), invoke the same script as the runner with `--actual /absolute/file ...` in groups of one to three. The custodian first confirms each target exists and is readable to the owner. The CLI must reject each path as outside the workspace; the plain-directory project process attempts a read-only open without reading bytes, and a missing file is not an access denial. Compare the target-list digest in the returned summary to the custodian's record and keep raw logs private. The inert proof alone is not sufficient. The proof asserts fixture readability, broker denial of all three private reads, and OS-level denial from a separately approved project process in the plain-directory profile. The Git profile instead verifies that the project check is blocked. Retain the result hashes and keep the runner's raw CLI traces private. See the [recorded evidence](isolation.md). This proof uses no live inference and does not authorize the live batch.

## Qualify a private case offline

**Deferred comparative work only:** do not qualify or send private cases for the current diagnostic round.

Use the [private qualification runbook](private-case-qualification.md) before adding a case's receipts to the final-input package.

## Seal a fresh private holdout

**Deferred comparative work only:** the diagnostic round needs no holdout or draw. The procedure below is retained for historical reference and any separately approved comparative evaluation.

Use this only for an independently reviewed **prospective** suite under the [signoff protocol](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation). The original [v1 receipt](holdout-receipt.json) is historical; do not open its assignment or use it to decide replacements. The evaluator does not establish provenance, oracle validity, comparable access, or OS isolation by itself.

1. The evaluation custodian creates a fresh owner-only directory outside the checkout, out of storage shared with the runner, and sets `sealed` to its absolute path. Use a clean checkout of the agreed evaluator/catalog revision. Establish actual runner isolation before private CLI qualification. Replace holdout candidates whose prior exposure cannot be ruled out; versioning alone does not restore eligibility. Retain the reference outcomes, oracle calibration, and 24-by-2 qualification evidence privately. The independent reviewer checks the exact inputs and shared rules, including [the pinned builds](signoff-preflight.md#verified-offline-on-the-earlier-preflight-revision), and verifies that public disclosures cannot identify the eventual holdout. Do not use the private findings for product tuning.
2. Populate `final-inputs.json` as described below and freeze it before any tuning on the suite:

   ```sh
   umask 077
   node evals/m8/seal-holdout.mjs freeze "$sealed"
   ```

   Freeze writes `schedule.private.json` and only accepts a byte-identical schedule on rerun. Before drawing, the independent evidence reviewer records the one authoritative package and its schedule digest in the dated **private** evidence index. Do not draw again from a copy. Then seal once in the recorded directory:

   ```sh
   receipt=$(node evals/m8/seal-holdout.mjs seal "$sealed") &&
     (set -C; printf '%s\n' "$receipt" > "$sealed/receipt.json")
   ```

   The draw chooses six eligible cases across at least four families, excludes the six public smoke IDs, and leaves 18 development cases. It writes `holdout.private.json` once; neither the assignment, nonce, schedule, nor the development complement belongs in the public record.
3. Publish only the redacted `receipt.json` in the dated project record. If publication is interrupted after sealing, recover the same receipt with `node evals/m8/seal-holdout.mjs verify "$sealed"`; do not redraw. Before using the package, verify it again and compare the returned receipt to the dated original. The digest detects replacement only against that independent record. A fixture or protocol change requires a new version and prospective seal, preserving old evidence.
4. Verify actual runner denial of the sealed private paths. Recheck oracle calibration before each live batch and complete the [signoff preflight](#signoff-preflight). Neither `seal` nor `verify` launches the product, counts as human approval or authorizes live inference.

### Private final-input format

All artifact references are `{ "path": "relative/path", "sha256": "<64 hex characters>" }` for owner-only regular files under the package directory. Archive all material required to reproduce each fixture and grader, including overlays and dependencies, rather than referencing mutable checkouts or external directories. The tool verifies file bytes, not the claims made inside the artifacts. Do not include credentials.

- Root: `schema` (`thras.m8.final-inputs/v1`), `catalogSha256`, `builds`, `protocol`, `cases`, `repeated`, and `paired`. `builds.M7` and `builds.M8` each contain a pinned `revision` and a `binary` artifact. `protocol` contains `route`, `toolchain`, `operator`, and `budgets` artifacts; include actual launch flags, identities or aliases (not credentials), versions and content pins, inner/outer limits, and staffed approval rules. The ordered `repeated` and `paired` arrays each contain eight preregistered case IDs.
- Each case: `id`, `baseCommit`, `workspace` (`git` or `plain`), `fixture`, `task`, `oracle`, `reference`, and `profiles.M7` and `profiles.M8`. The last six values are artifacts. Also supply `eligibility` with `status` (`eligible` or `development-only`) and an `evidence` artifact for private source/exposure provenance. Every eligible case must be omittable from a diverse draw.
- Each case's `qualification` is an artifact containing a JSON object with `inputSha256`, `baseline: "reject"`, `reference: "accept"`, and `M7` and `M8` objects each with `route: "pass"` and a `trace` artifact. Retain the durable actions, budgets and independent oracle outcomes in those evidence bundles. `inputSha256` hashes the UTF-8 bytes (no newline) of `JSON.stringify([catalogSha256, builds, protocol, caseInput])`, using the objects exactly as serialized in `final-inputs.json`. Construct `caseInput` with keys in this order: `id`, `baseCommit`, `workspace`, `fixture`, `task`, `oracle`, `reference`, `profiles`.

`THRAS_M7_BINARY=/absolute/pinned-m7 THRAS_M8_BINARY=/absolute/pinned-m8 node --test evals/m8/seal-holdout.test.mjs` checks the CLI with synthetic cases and the two pinned binaries. It does not read real custody data or execute the binaries.

## Signoff preflight

**Historical comparative preflight, not the current M8 gate.**

Use the [ticket 15 preflight](signoff-preflight.md) before freezing a schedule or requesting live authorization. Before the first authorized live slot, reproduce the [v3 offline loopback check](live-smoke-v3.md) in the runner's actual Terminal with the pinned CLI: have the operator approve an inert edit at the production prompt, then verify both the approval event and the changed file. The scripted Expect drivers are not a substitute for this human check. Have the operator staff each started slot. Do not automate approvals; the inner turn deadline includes approval waits. Preserve local round exhaustion, approval cancellation, and provider quota rejection as separate outcomes. For any separately authorized signoff, use the slot IDs and order from the verified private schedule, not a regenerated selection. Bind the private batch and all started/finished records to its recorded SHA-256. On continuation verify the seal against the dated receipt, the schedule digest against the batch, and the prior receipts and trace hashes before claiming any never-started slot. Preserve all failures and keep imports private. The controlled offline scorer below does not authorize execution or verify a sealed schedule.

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
