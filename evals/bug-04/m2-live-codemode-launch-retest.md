# M2 issue 06 — Code Mode worker launch retest

**Result:** The native-descriptor regression passed, and live Code Mode successfully performed brokered reads. These earlier attempts did not pass the full live BUG-04 gate: the edit approval expired before a decision, so no fix or project check ran. A [subsequent authorized trial passed](m2-live-codemode-launch-pass.md).

[Issue 06](../../.scratch/m2-code-mode/issues/06-fix-code-mode-worker-verification-during-live-inference.md) · [Original failed live review](m2-live-chatgpt-evidence.md) · [Deterministic M2 gate](m2-evidence.md)

## Diagnosis and deterministic evidence

On macOS 26.6.2 (25G83) arm64, the native `getaddrinfo` path left a `com.apple.netsrc` kernel-control datagram socket in the CLI process without `FD_CLOEXEC`. The initial probe ran before the provider dial, while the old worker launch after the dial inherited the socket. The worker correctly refused it before receiving script source. The original live attempt did not record descriptor metadata; a localhost-only scripted provider using the native resolver independently reproduced its exact error.

`80c7f9c` switches to `posix_spawn` with `POSIX_SPAWN_CLOEXEC_DEFAULT`, explicitly passing disconnected stdio and the two broker pipes. It does not change parent descriptor flags or relax the worker verification. The existing unexpected-descriptor negative test and production-binary isolation/IPC probes passed. The no-cgo fallback passed.

- `TestCodeModeWorkerAfterNativeProviderDNS` reproduced the rejection before the launch fix; after it, the script completed one brokered read following provider I/O.
- `TestCodeModeWithdrawsAfterWorkerVerificationFails` reproduced repeated offers before the fix. After it, the original failed attempt had a trace with zero nested calls; the rest of the invocation omitted `code`, refused an unsolicited call, and retained direct reads. A new invocation offered `code` and used it successfully. Ordinary script errors did not withdraw the tool.
- `go vet ./...` and `go test ./... -count=1` passed. The full suite on `80c7f9c` with `THRAS_TEST_M2_DEADLINE=1` also passed, including the actual edit approval deadline (60.240 s elapsed).

## Live retests

All attempts used fresh BUG-04 v1 fixtures at `7fe4d463191f3d68f929ec4194f36838888a152a`, the authorized included-plan registration and `gpt-6-luna` over ChatGPT Responses, with purchased credits off, no API key and no fallback. Baseline project checks and independent verifiers failed for the expected overlap. Go 1.25.5 and Node v22.20.0. Quota and monetary cost were unknown.

| Revision | UTC (2026-11-20) | Model responses | Input / output tokens | Observed trace outcomes |
|---|---|---:|---:|---|
| `80c7f9c` | 12:52:57–12:53:22 (25 s) | 6 | 4,599 / 378 | Worker verification passed; one scalar script completed. Three scripts used unsupported `await` syntax and failed before nested calls. No edit or check ran. |
| `f491484` | 12:54:57–12:56:22 (85 s) | 6 | 5,630 / 577 | After the tool declaration explicitly specified synchronous calls, four scripts completed with seven nested reads total. A fifth script requested an edit; approval expired and the edit was not applied. No direct project check ran. |
| `390a08a` | 13:18:32–13:19:49 (77 s) | 4 | 3,487 / 341 | Both nested reads completed. The next script reached edit review, but the 60-second approval expired. The model completed the turn without a fix; no project check ran. |

The independent verifier still reported the original overlap after all trials; all workspace diffs were empty. No manual repair or resume trial was performed. Raw sessions, traces, registrations, and credentials are private. The [passing follow-up](m2-live-codemode-launch-pass.md) reviews the nested edit within its deadline and separately approves the check.
