# M2 live review — BUG-04 with ChatGPT `gpt-6-luna`

**Result: failed.** Live inference reached the model, but every Code Mode worker launch during the turn failed verification. The repository remained unchanged. This is separate from the [passing deterministic M2 gate](m2-evidence.md). See the [issue 06 diagnosis and retest](m2-live-codemode-launch-retest.md) for subsequent evidence.

- **Harness:** `eb48d24d24a1ef836481259185e9073e212d9e11` · macOS 26.6.2 arm64 · Go 1.25.5 · Node v22.20.0. Fresh BUG-04 fixture v1 at `7fe4d463191f3d68f929ec4194f36838888a152a`. Both baseline checks failed for the expected pagination overlap.
- **Route:** One explicitly activated ChatGPT registration in isolated configuration. The operator confirmed included plan use and disabled purchased credits. The live catalog listed `gpt-6-luna`; the run used it on the ChatGPT Responses route with no API key or provider fallback.
- **UTC:** 2026-11-20 08:49:47–08:50:16 (29 s). Six live model responses; provider-reported 4,888 input and 622 output tokens (5,510 total; 0 cached input and 209 reasoning tokens). Remaining quota and monetary cost were unknown.

## Observed failure

1. The model selected `code`, but all three launches failed with `Code Mode isolation verification failed: unexpected inherited Code Mode worker descriptor`. `thras trace show` independently confirmed three failed runs, each with zero nested calls. No guest source was executed.
2. Between attempts the model made two successful direct reads. It eventually proposed a direct edit, but the turn had no remaining model round to consume its result and exited 1. There were no edit or check approvals, no writes, and no project-check execution in the live turn.
3. The unchanged workspace still failed the independent verifier after the turn, for the same pagination overlap. There was no resume trial and no manual patch repair.

## Review findings

- **Blocking live Code Mode:** The CLI offered `code`, but the worker’s descriptor check failed on launch after live provider I/O. The exact descriptor and how it arose are unverified. Trace and compare parent/child descriptor metadata before and after a live transport request, without logging descriptor contents or paths. Ensure the worker inherits only the intended handles; keep fail-closed verification in place.
- **Repeated unavailable offers:** The agent initializes its tool list once for the turn and continues to advertise `code` after worker isolation fails. In this run three attempts consumed half of the six model rounds. A verification failure should withdraw Code Mode for the rest of the invocation and retain direct tools.

Raw session records, script traces, credentials and account identifiers are private.
