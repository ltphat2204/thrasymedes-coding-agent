# 11 — Intended macOS executable: offline preflight

**Version:** 1.1 · **Current tracker disposition: resolved by maintainer-requested WAIVER / deferred live gate** for `v0.1.0-alpha.1`.
**Historical execution disposition: BLOCKED / ready-for-human**, not ready. The original evidence below is preserved as history, not a current active-ticket status.
**M9 live acceptance is not demonstrated. M9-AC-01 and M9-AC-02 remain unpassed/pending validation. No live attempt or pilot authorized.**

## Administrative release exception

The user explicitly requested closing the remaining tickets and preparing main and an alpha release. Tickets [11](issues/11-preflight-pinned-macos-build-offline.md) and [12](issues/12-verify-internal-tui-acceptance.md) are therefore resolved administratively, not by a passing acceptance test. Missing live-profile/isolation confirmation remains deferred. The blocked observations, hashes, failures and operator plan below retain their original meaning. Statements about unresolved tickets or branch confinement below describe the original preflight work, not this later documentation change.

Before any future live attempt, revalidate the exact intended build/profile, establish isolation and obtain separate bounded live authorization. Neither an alpha release nor this waiver opens M8.5 or invites participants. See the [current milestone](../../docs/milestones/0011-full-screen-tui.md) and [authorization handoff](12-acceptance-handoff.md).

Sources: [ticket 11](issues/11-preflight-pinned-macos-build-offline.md),
[working spec](spec.md#testing-decisions), [ATS M9](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui),
[milestone](../../docs/milestones/0011-full-screen-tui.md),
[public BUG-04](../../evals/bug-04/README.md),
[runner contract](../../evals/m9/README.md),
[artifact manifest](evidence/11-artifact-manifest.json).
Prior tickets [03/04](03-04-integration-evidence.md), [05/06](05-06-integration-evidence.md),
[07–10](07-10-integration-evidence.md) and [review fixes](review-fixes-evidence.md)
are implementation context, **not evidence bound to this executable**.

## Identity, build and retention

| Item | Actual value |
|---|---|
| Production source | Clean `2683829b83a81de39d1ba652017bdb674a6cbe9a`, integration baseline, extracted with `git archive`; no private evaluation input |
| Harness | `83e413cf4927cb17f36150ee3797198de425a046`, branch `m9/11-preflight`, worktree `/tmp/thras-m9-11`; test/scripts only, no production-source diff |
| Executed candidate | `/tmp/thras-m9-11-artifact.zYYC22/thras-pinned` — ordinary `go build ./cmd/thras`, **not** `go test -c`, no fixture build tag or product transport hook |
| Candidate SHA-256 | `6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269` |
| Independent rebuild | `/tmp/thras-m9-11-artifact.zYYC22/thras-pinned-rebuilt`; same hash and byte-for-byte `cmp`, built with `-a` at the different harness-source path |
| Platform | Mach-O arm64; macOS 26.6.2 / 25G83, Darwin 25.6.0; Go 1.25.5, CGO=1; Apple clang 21.0.0, SDK 26.4 |
| Fixture tools | Node v26.9.0, Git 2.50.1 (Apple Git-155); no package manager/install, submodule, lockfile or LSP required for BUG-04 |
| Source archive | `/tmp/thras-m9-11-artifact.zYYC22/source.tar`; SHA-256 `366ec84b5a584ef0f515892f8554c58768eadd3a14b81dbcb144471ae505d2f7` |
| Durable binary copy | `/Users/ltphat/.thras-m9-11-preflight.zYYC22/thras-pinned`; identical bytes/hash (execution evidence uses the `/tmp` path above) |
| Durable evidence archive | `/Users/ltphat/.thras-m9-11-preflight.zYYC22/preflight.tar.gz`; SHA-256 `11c4b9da1a0e2b73edc759d48de11ea4b921e1550b50585ccc4c2b5a2980696c` |

The archive retains final candidate/rebuild, clean source archive, build metadata,
raw logs, PTY streams, journals, actual workspace/Git/checkpoint snapshots,
calibration copies, and superseded/failed offline logs. `FILES.sha256` covers
2,547 retained files; the small checked-in manifest pins key files. Raw artifacts
and large executables are **not in Git**. `/tmp` is the execution location, not a
permanent-storage promise; the private external archive is the retention copy.

Reproduce using the recorded toolchain and existing module cache, from the
extracted source (no module downloads):

```sh
env GOTOOLCHAIN=local GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 \
  GOPROXY=off GOSUMDB=off go build -mod=readonly -trimpath -buildvcs=false \
  -ldflags='-buildid= -B 0x2683829b83a81de39d1ba652017bdb67' \
  -o /external/path/thras-pinned ./cmd/thras
```

The fixed 16-byte Mach-O UUID uses the source revision's first 32 hex digits.
Full revision/build provenance is external (`BUILD.txt`, `go-version-m-pinned.txt`,
compiler/SDK metadata, source hash), not an invented embedded version string.
Reproducibility is demonstrated on this recorded host/toolchain, not asserted
across arbitrary compilers/SDKs. Default Go UUIDs differed across source paths;
omitting UUID entirely produced a loader-rejected binary. Neither superseded
build is the final executable or final evidence below.

## Declared profiles — confirmation is not inferred

**Executed offline profile:** `m9-offline`, custom `openai-chat-completions`,
numeric loopback endpoint, account alias `m9-fixture`, model `fixture-model`,
synthetic env credential, fresh isolated HOME/config/state per fixture,
`--workflow direct`, direct workspace, default per-edit approval unless a named
auto-write scenario opts in. TUI uses controlling PTYs, `TERM=xterm-256color`,
80×24 initially. Each command verifies the actual candidate file hash before
launch. Real CLI arguments reach its ordinary `main`; every TUI's final argv and
raw PTY output are retained. The Go runner and controlled check-child fixture
programs are not mislabeled as the candidate.

The test-only seam adapts existing deterministic Responses scripts at their
**external wire boundary** to the supported custom-provider protocol. The real
provider decoder, app, Tool Broker, process launcher, lease, journal and Git
validation run in the candidate. Its custom route remains pinned across resume.
Ambient credentials/config/proxies are removed; non-loopback HTTP(S) uses a dead
proxy. No live network inference, browser/sign-in/out, account selection, catalog,
model probe, private holdout, or evaluation-custody operation was performed.
Directory separation here is **not** a dedicated-account/VM isolation proof.

**Intended live profile:** not confirmed. No named operator, non-secret active
ChatGPT account alias, exact model/variant, limits, billing/plan controls, runner
identity, terminal, spend/attempt budget or authorization was supplied. The spec's
ChatGPT support and historical M8 authorizations do not fill those fields.
The offline custom profile must not be silently substituted for a live profile.
Live usage/cost are not applicable to these scripted runs, not measured live zeros.

## Final artifact-bound evidence

All paths in this section are under `/tmp/thras-m9-11-artifact.zYYC22/` and archived.
Only `final-pinned/` and `harness-race-pinned.log` refer to the final SHA above.

Command (through `rtk proxy sh -c`):

```sh
bash evals/m9/preflight.sh \
  /tmp/thras-m9-11-artifact.zYYC22/thras-pinned \
  6941684ff88732454283ba1c476374a57870baec85bf620ba078cb34ecfdc269 \
  /tmp/thras-m9-11-artifact.zYYC22/final-pinned
```

**PASS: 25 top-level Go tests, no skips, 31.369s; seven public-oracle regressions,
no skips.** The runner rehashes after the tests. The manifest pins safety log
`09ccbdaabc882ca5b7028284b89170b18db13171559870875be6ca5f8a6d8486`
and oracle-regression log
`87353fc8c7662643bbf521d2757343b0d3fc8f006dce5cc0e262033c78ccf76d`.

| Safety behavior | Final production-entrypoint tests / independent observations |
|---|---|
| Default exact approval/denial and ordinary CLI/JSONL | `TestTUIExactFocusedApprovalAndDenial`, `TestTUIStaleAndCanceledRequestsNeverApply`; CLI `TestRunAppliesOnlyTheReviewedEditAndContinues`, `TestRunDeniedEditDoesNotAuthorizeTheNextProposal`, `TestRunBlocksEditsWithoutUsableInteractiveApproval`. Pre/postimage bytes, distinct decisions, no denied/stale effect; real JSONL and private receipts, no piped-yes approval. |
| Active Stop, not idle cancellation | `TestTUIStopCancelsActiveCheckAndStaysInSession`: actual child readiness/process flock, controlled pipe-drain window, stopping until terminal outcome, workspace mutation lease held during drain then released, session controller still held until exit, no queued second check; only a fresh instruction continues. `TestTUIExitWaitsForCanceledCheckDrain` covers Ctrl-D/C and SIGINT/TERM. |
| Unknown vs durable completion / no replay | `TestTUIResumeDurableEditPreservesUserSentinelWithoutReplay`, `TestTUIResumeMissingEditResultIsUnknownAndNeverReplayed`: preserved independent user sentinel, unchanged applied bytes, no second start/effect; missing result explicitly unknown, reopen alone dispatches nothing. |
| Eligible auto-write, CLI/TUI parity | `TestAutoWriteCLIRecordsSessionAuthorizationAndCompletedDiff`, `TestAutoWriteTUIShowsModeAndCompletedDiffWithoutPrompt`: exact completed edit, separate authorization→start→result chain, one attributable checkpoint, no per-edit prompt. |
| Command/Git boundaries | `TestAutoWriteKeepsProjectCheckApprovalInBothPresentations`, `TestAutoWriteCannotEnableCommandsOrPublishGitInEitherPresentation`: denied check never starts, markers absent, shell/commit/push requests refused, unrelated staged work and actual HEAD/index bytes unchanged. |
| Protected nested/child/restore classes | `TestAutoWriteKeepsNestedCodeModeApprovalInBothPresentations` denies nested edits with unchanged bytes/no nested edit start/checkpoint. `TestDelegatedWriterScopeApprovalAndAttribution` exercises six CLI cases, including opted-in parent with approved/denied/unavailable child decisions; grant is not inherited. TUI has no delegated-turn launch entrypoint; do not claim a TUI child-launch test. `TestAutoWriteRestoreKeepsExplicitConflictAwarePolicyInBothPresentations` checks checkpoints created by either presentation: `/undo` grants nothing, stale explicit CLI undo preserves user sentinel/history, only a fresh exact matching explicit CLI undo restores the preimage; HEAD/index preserved. Restore retains its existing explicit conflict-aware policy, not an invented approval prompt. |
| No inherited opt-in | `TestAutoWriteNeverSurvivesCLIOrTUIResume`: all four CLI/TUI directions, fresh review denied, user sentinel unchanged, exactly one original authorization/effect. `TestAutoWriteResumeOptInIsRefusedWithoutAppending` refuses regrant on resume. |
| Exact Git proposal | `TestTUIWorkflowExactReviewDenialUsesHeldSession`, `TestTUIWorkflowStaleReviewedApprovalNeverChangesHeadIndexOrGate`, `TestTUIWorkflowEditConsentAndPushInputCannotAuthorizeCommit`: denial, changed index/base/file, edit consent and push input cannot advance commit; actual HEAD/index/history/gate checks. `TestTUIWorkflowExactApprovalCommitsOnlyReviewedWork`: only reviewed file/parent/message committed; unrelated staged/unstaged/untracked bytes retained, one decision/start/finish, reopen does not replay. |
| Terminal restoration | `TestTUIStreamsProductionTurnAndRestoresTerminal` and the stop/review/recovery cases verify raw terminal state restored, alternate screen left, cursor shown and bracketed paste disabled; independently checked process exit. |

Focused `go test -race` on the **assertion harness**, still launching the same
non-race final candidate, passed four tests (4.620s): active Stop, missing-result
recovery, restore parity and BUG-04. Log: `harness-race-pinned.log`, hash
`169315ecf130020dd1614607b3c7d5660d7cd5212972e2daf399c7fb10a20580`.
This is not a claim that the retained executable was race-instrumented.

Default (no external-binary environment) focused harness regression passed
(12.310s), including three pin/fail-closed tests, restore, BUG-04 and four Git
scenarios: `default-harness-regression.log`. Runner tests passed 2/2:
`runner-tests.log`. Missing identity/hash refuses before launch, mismatch cannot
launch a sentinel executable, and a non-loopback fixture refuses before use.
Historical feature-wide full-suite passes remain in the review-fixes record;
no new full-suite pass is claimed here. No product source or permission policy
changed. `git diff --check` passed.

## Public BUG-04 v1 qualification and calibration

- Starting revision **`7fe4d463191f3d68f929ec4194f36838888a152a`**, fixture v1.
  Only `pagination.cjs` may change; `pagination.test.cjs` stays untouched.
- `TestTUIBUG04OfflineRehearsal` uses a **standalone Git checkout**, not a hidden
  plain-directory conversion. Default mode, direct workflow; scripted read and
  explicit pre-effect review/approval of the exact edit. No automatic or
  brokered project check: the Git boundary remains in force.
- Final attempt directory is discoverable in `final-pinned/safety.log` and
  `final-pinned/fixtures/TestTUIBUG04OfflineRehearsal-*/home/fixture.log`.
  Baseline project/oracle logs exit **1/1** for pagination overlap; after approved
  edit project/oracle exit **0/0**, independent oracle prints **PASS**. HEAD/index
  unchanged; only the allowed paginator differs. PTY, journal, workspace and
  evaluator logs retained. Oracle code/output and reference never enter model
  context; this is deterministic known-fix rehearsal, **not live model success**.
- Independent calibration is separate from that agent fixture:
  `oracle-calibration/calibration.json`. Baseline copy `thras-bug-04-yUVJjX`
  rejects with project/oracle **1/1**. Separate reference copy
  `thras-bug-04-pwTBUU` accepts with **0/0**. Evaluator lives in
  `/private/tmp/thras-m9-11/evals/bug-04`, outside both workspaces. Seven public
  regression tests also reject altered checks, added hidden paths and bad
  behavior. No private holdout was inspected or dispatched.

## Failed/superseded offline work (not hidden or credited)

- Identity and runner regressions first failed before their seam/script existed;
  red/green logs are archived (`m9-11-red-*`, `m9-11-green-*`).
- `smoke.log`: test-CA HTTPS redirection failed macOS native certificate trust.
  No keychain/system-trust changes were made. Supported custom loopback route
  replaced that fixture approach; `smoke-custom.log` also exposed an incorrect
  config path, corrected to trusted `~/.config/thras/config.yaml`.
- `safety-initial.log` / `auto-and-git.log`: workflow tests matched `Workflow` in
  retained fixture **paths**, sent review keys too early. Synchronize on the full
  rendered workflow title instead (test change only). An explicitly OpenAI-model
  CLI test was outside the declared custom profile and refused setup; it is not
  rebranded as a passing native-Responses regression. The final runner declares
  a bounded supported selection and includes other ordinary CLI/JSONL gates.
- Initial candidate `dce4…bd80` passed focused gates but had path-dependent UUID
  bytes. A `-B none` variant `28d4…ea09` failed macOS dyld (`final-repro/safety.log`).
  A fixed revision-derived UUID produced the final **`694168…c269`** candidate,
  identical across two source paths; **all 25 safety/rehearsal tests and four
  race-harness gates were rerun** against that exact final file. Prior logs are
  not evidence for it.

## Historical human handoff / stop conditions (still required for validation)

The original ticket 11 validation could not be completed until these missing confirmations were recorded. That validation remains incomplete despite administrative closure; passing offline checks is insufficient.

1. **Adopt identity:** maintainer confirms the exact final executable hash,
   source revision, retained location and intended macOS terminal/platform. If
   source/build/trust profile changes, rebuild/pin and rerun affected evidence;
   never reuse a temporary test executable or a superseded hash.
2. **Confirm profile without implicit live work:** name the operator and staffed
   approval terminal; record non-secret provider/protocol, endpoint/account
   alias, exact model/variant, context/output/tool/turn limits, workspace/profile
   flags and intended BUG-04 scope. Confirm eligible ChatGPT plan/billing controls
   with purchased-credit use disabled if that is the chosen route. Unknown means
   blocked; no fallback, login, catalog or inference is implied by this document.
3. **Qualify isolation:** declare the dedicated runner account or VM and evaluator
   identity/paths. Demonstrate with inert files that the runner cannot read the
   oracle/reference/private material. Same-account outside-directory rehearsal
   above does not establish this. Keep reference/oracle outside the live workspace.
4. **Complete preflight only after the record is complete.** Ticket 12 still needs
   a **separate explicit authorization** naming executable/hash, public case v1,
   profile/account/model, one intended attempt (or an explicitly bounded budget),
   spend ceiling and stop conditions. Historical permissions do not carry over.
5. **Planned operator steps, not executed:** create a new pinned BUG-04 checkout;
   independently capture baseline project/oracle failure; keep `.git`, default
   edit mode and `--workflow direct`. With the confirmed route only, open the
   retained executable's `tui`, enter the task, observe streaming, Ctrl-R inspect
   the full diff, explicitly y/n only the exact in-scope action. No auto-write for
   AC-01. Independently run project/oracle from the evaluator context, inspect
   actual bytes/diff/HEAD/index and receipts. Reopen without a fresh instruction
   to check no replay. A plain copy with a brokered check is a **different** profile
   requiring explicit qualification and separate check approval; do not remove
   `.git` silently.
6. Retain failed/partial attempts and unknown effects, classify them honestly;
   stop on wrong route/account, missing review, scope drift, inability to grade,
   unexpected publication, exhausted allowance or safety violation. No automatic
   retry, reference-patch repair credited as model success, or pilot invitation.

After steps 1–3 satisfy ticket 11, update this readiness record to `ready` and
reconcile milestone/ATS offline state. Only separately authorized ticket 12 may
attempt the live task and decide M9 disposition. Neither M9 criterion is passed
by this record.

## Historical branch disposition

All work is confined to `/tmp/thras-m9-11`, branch `m9/11-preflight`, and the
external artifact locations above; the original integration checkout was not
written. The latest local `integration/m9-full-screen-tui` is `2683829` and was
merged into this branch (`Already up to date`, ancestor retained). Production
source/module files are unchanged from that revision; only tests, the bounded
offline runner, tracker/evidence and synchronized milestone/ATS notes changed.
Ticket 12 is untouched. Documentation-only handoff changes do not change the
candidate bytes or claim a new safety/full-suite run.
