# BUG-04 recovery candidate — preflight

Status: **offline checks and inert separate-account proof passed; live validation blocked.** This is development evidence for [M8-AC-01, M8-AC-02 and M8-AC-05](../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization), not final-build signoff.

**Decision:** Keep the existing M8 signoff requirements. The solo maintainer will keep the sealed assignment in an owner-only location outside the checkout and not open it until the matched builds and grading protocol are frozen. No extra custodian account or timed encryption. This is a maintainer commitment, not a technical guarantee against the maintainer. The separate runner account still must be unable to read the private manifest, graders, or reference fixes. Early disclosure invalidates the assignment for signoff.

## Pinned candidate

| Input | Provenance |
| --- | --- |
| Source | Clean archive of `22b72f7d497c3e2c3e8d76e1c80314a09dbad034`; uncommitted checkout changes excluded |
| CLI SHA-256 | `f4dd1b589eb8ab09dde6c2a8aa17cac6a967ad06e5d0a982b4841449d0b28642` |
| BUG-04 fixture | Version 1, revision `7fe4d463191f3d68f929ec4194f36838888a152a`; same prompt and independent oracle as the original attempt |
| Environment | macOS 26.6.2 arm64, Go 1.25.5, Node 26.9.0, pnpm 10.22.0; pinned TypeScript 5.8.3 and TypeScript Language Server 4.4.1 |

## Checks completed

| Check | Result | Private evidence in `~/.thras-m8-preflight.Em00E6/` |
| --- | --- | --- |
| [BUG-04 calibration](calibrate-bug-04.mjs) | Independent oracle rejected the baseline and accepted the reference. | `bug-04-calibration.json` |
| [Offline development smoke](run-smoke-offline.mjs) | Six production CLI attempts with scripted approvals; six independent oracle passes. | `offline-smoke-summary.json` and `offline-smoke/` |
| [M8 reliability map](reliability.md) | All 39 named tests for the 20 system cases and memory check passed with no skips. Includes real Code Mode approval deadline (60.15 s), delegated explorer deadline (45.15 s), and the real pinned TS-01 language server (4.86 s test run). | `reliability.jsonl` (SHA-256 `fcdaf9027e535641532b009e2f792f83d76776d6b2b07cb62519f6be7a71ada4`) |

## Before any live inference

1. **Prospective holdout sealed.** The [dated receipt](holdout-receipt.json) records the exact catalog revision and digest, seal digest, and counts. The manifest remains owner-only at `~/.thras-m8-prospective-holdout-v1/holdout.private.json`; it was not opened by the maintainer assistant. The original live attempt remains development evidence and is not covered by this seal.
2. **Inert separate-account proof passed.** The operator ran the following command as the Standard runner account (UID 502). The [receipt](isolation.md#bug-04-recovery-candidate) matched the pinned digest above and confirmed three broker read denials in each profile, a blocked Git-backed project check, and an approved plain project process unable to read any of the three inert files. Command retained for reproduction:

   ```sh
   stage=/Users/Shared/thras-m8-proof.0zpw5O
   sudo -H -u thras-m8-runner /usr/local/bin/node "$stage/prove-isolation.mjs" \
     "$stage/thras" 502 "$HOME/.thras-m8-preflight.Em00E6/inert"
   ```

   The proof used loopback only and spent no live slot. The operator also confirmed direct runner denial on the actual holdout manifest (`0600` in a `0700` directory) using this command; no manifest contents were read:

   ```sh
   sudo -H -u thras-m8-runner /bin/test ! -r "$HOME/.thras-m8-prospective-holdout-v1/holdout.private.json" \
     && echo 'PASS: runner cannot read the holdout manifest'
   ```

   The pinned BUG-04 verifier and reference patch are in the separate owner-only preflight archive. The operator confirmed that the runner could not read either file with this check:

   ```sh
   grader="$HOME/.thras-m8-preflight.Em00E6/source/evals/bug-04"
   sudo -H -u thras-m8-runner /bin/sh -c '[ ! -r "$1" ] && [ ! -r "$2" ]' sh \
     "$grader/verify.mjs" "$grader/reference.patch" \
     && echo 'PASS: runner cannot read the BUG-04 verifier or reference'
   ```
3. **One separate development attempt authorized; waiting for the operator's Terminal.** Limits: one BUG-04 attempt on `chatgpt` / `gpt-6-luna`, ChatGPT plan only, no paid credits or fallback, and human approval. The read-only stage contains the pinned CLI and public fixture only. Its launcher checks the account, TTY, model availability and pin, and uses the new exclusive slot `~/.thras-m8-recovery-live-v1/BUG-04`. Its SHA-256 is `9c3ca375782ef4a2ea377f230c0b075d4c9e0d6c8baed6c20a24dc96d5a17e9e`; a disposable stub run exercised the pinned preparation, exact CLI flags, attempt recording, and replay refusal without inference. Do not use the [old launcher](start-live-bug-04.mjs) or repeat an already-started run.

   ```sh
   sudo -H -u thras-m8-runner /usr/local/bin/node \
     /Users/Shared/thras-m8-recovery-live.xOSZFv/start-recovery.mjs
   ```

   Keep raw traces private. Review the candidate diff before running the [independent verifier](../bug-04/verify.mjs), which executes the candidate source. Keep turn status, approvals, edit evidence and independent verdict separate.

The [original live batch](live-smoke.md) stays partial: one started, zero passed, five unstarted. No slot was launched or replaced by this preflight. A fresh BUG-04 pass would validate the recovery on that route, not clear the [M8 pilot gate](verdict.md).
