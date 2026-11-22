# BUG-04 recovery candidate — preflight

Status: **offline checks passed; live validation blocked.** This is development evidence for [M8-AC-01, M8-AC-02 and M8-AC-05](../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization), not final-build signoff.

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

1. **Verify the private holdout seal.** A dated receipt or equivalent provenance must establish that the split was frozen before benchmark-driven tuning. No receipt was available in the checked-in evidence or prior handoff. Do not open, publish, or recreate holdout cases to satisfy this check.
2. **Run the staged inert separate-account proof.** The executable was copied byte-for-byte to `/Users/Shared/thras-m8-proof.0zpw5O/thras` alongside only the inert proof scripts. The Standard account still exists (UID 502); noninteractive `sudo` requires a password. Run this in the maintainer Terminal and check that the returned build SHA-256 matches the pinned digest above:

   ```sh
   stage=/Users/Shared/thras-m8-proof.0zpw5O
   sudo -H -u thras-m8-runner /usr/local/bin/node "$stage/prove-isolation.mjs" \
     "$stage/thras" 502 "$HOME/.thras-m8-preflight.Em00E6/inert"
   ```

   Expect three broker read denials in each profile, a blocked Git-backed project check, and an approved plain project process unable to read any of the three inert files. The proof uses loopback only; it does not spend a live slot. Reconfirm that actual grader inputs remain outside the runner account before launch.
3. **Authorize a separate one-attempt development run.** Proposed limits: one BUG-04 first attempt, `chatgpt` / `gpt-6-luna`, ChatGPT plan only, no paid credits or fallback, human TTY approval. Confirm route/model availability on the dedicated account after approval. Use a new exclusive evidence namespace; do not use the [old launcher](start-live-bug-04.mjs), which is pinned to the original batch namespace. Record attempt start before inference, keep raw traces private, and grade the resulting candidate with the [independent verifier](../bug-04/verify.mjs) under the maintainer account. Record turn status, approvals, edit evidence and independent verdict separately.

The [original live batch](live-smoke.md) stays partial: one started, zero passed, five unstarted. No slot was launched or replaced by this preflight. A fresh BUG-04 pass would validate the recovery on that route, not clear the [M8 pilot gate](verdict.md).
