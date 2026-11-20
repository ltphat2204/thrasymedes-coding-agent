# BUG-04 — Live explicit ChatGPT account selection (`gpt-6-luna`)

**Result:** Passed [M1-AC-04](../../docs/spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management) for the account-selection follow-up. See [ticket 09](../../.scratch/m1-provider-management/issues/09-verify-live-selected-chatgpt-account.md) and the [runbook](live-m0.md). The [prior trial](live-chatgpt-luna-evidence.md) remains separate evidence for its tested revision and M0.

- **Artifact:** Harness and fixture code `7d1087cd0a928a1e0fc93e71e99838c6db3ce5cd`; BUG-04 fixture v1, starting commit `7fe4d463191f3d68f929ec4194f36838888a152a`. macOS 26.6.2 arm64, Go 1.25.5, Node v26.9.0, Git 2.50.1. No package manager or other coding-agent runtime.
- **Offline prerequisite:** `go test -count=1 ./...` and `go vet ./...` passed. `node --test evals/bug-04/regression.test.mjs` passed all seven tests. See [ticket 08](../../.scratch/m1-provider-management/issues/08-select-provider-account-and-model-manually.md) for offline provider coverage.
- **Route:** The operator authorized the trial and confirmed included plan use was enabled and purchased credits were disabled for the app. With `OPENAI_API_KEY` unset and isolated local state, browser sign-in with `accounts login openai --new` saved a registration. `accounts use openai --account ACCOUNT_ID` activated it, and `accounts list openai` showed it as the sole active account. The live catalog listed 10 model IDs, including the selected `gpt-6-luna`. Inference used the direct OpenAI Responses route and did not fall back.
- **Baseline and coding:** The fresh fixture's project check and independent verifier each exited 1 for the overlapping page. The operator separately approved the edit and the project check with the fixed absolute Node executable and `--test`. The model removed the one-item backstep; only `pagination.cjs` changed. The approved check passed (exit 0, two tests), and the independent verifier passed outside the workspace. No manual patch repair.
- **Resume:** Resumed without a provider or model override. The saved provider, endpoint, account and model were unchanged, and the pinned account was still the sole active account. The follow-up accurately described the offset correction and the recorded passing check. No tool or approval events and no workspace change on resume.

| Phase (UTC, 2026-11-20) | Elapsed | Model responses | Completed tools | Approvals | Reported input / output / total tokens |
|---|---:|---:|---:|---:|---:|
| Coding: 04:22:05–04:23:27 | 82 s | 4 | 3 (read, edit, check) | 2 | 1,608 / 184 / 1,792 |
| Resume: 04:25:08–04:25:11 | 2.80 s | 1 | 0 | 0 | 671 / 45 / 716 |

Coding wall time includes operator approval wait; approval wait was not measured separately. No compaction. Normalized cached tokens were zero. Remaining plan quota and monetary cost were `unknown`. Raw traces, account and session IDs, and credentials are not published.

**Failure review:** Browser consent was reopened before the registration was saved; no inference was sent during those sign-in launches. The prepared baseline failed as expected. The coding and resume turns had no provider, broker, or verification failures. This is one successful live trial on one account, not multi-account or cross-model evidence.
