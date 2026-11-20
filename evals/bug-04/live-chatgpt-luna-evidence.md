# BUG-04 — Live ChatGPT plan attempt (`gpt-6-luna`)

**Result:** Passed M0-AC-01–03 and M1-AC-04. See the [ATS](../../docs/spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli) and [runbook](live-m0.md).

- **Artifact:** Harness and eval suite `1c47236c7f0cc9d5566cd5bff14ed9061fef2c38`; BUG-04 fixture v1, generated starting commit `7fe4d463191f3d68f929ec4194f36838888a152a`. macOS 26.6.2 arm64, Go 1.25.5, Node v26.9.0, Git 2.50.1; no package manager. The harness was the compiled Go CLI; Node ran only fixture tooling and the project check.
- **Offline prerequisite:** At the tested revision, 168 Go tests, the full Go race suite, `go vet`, and all 7 Node verifier tests passed. The [scripted BUG-04 evidence](m0-evidence.md) covers the deterministic approval, effect and resume scenarios separately.
- **Route and approval:** Explicitly authorized live attempt. One eligible local ChatGPT connection, direct OpenAI Responses, `gpt-6-luna` from the live catalog, no API key, and the operator confirmed purchased credits were off before catalog access and inference. Standard broker tools, interactive per-action review, and absolute Node executable with fixed `--test` argument. Resume used the saved route without provider or model flags and ran non-interactively. Sampling, context ceiling and provider-enforced output limit: unknown or not set.
- **Baseline and scope:** The fresh fixture's project check and independent verifier each exited 1 for the overlapping-page defect. The approved live patch removed the one-item backstep; only `pagination.cjs` changed. The approved project check exited 0 (2 tests, no failures). The independent verifier, run outside the workspace, passed. No manual patch repair.
- **Resume:** Same session and pinned model route; accurately described the offset correction and the recorded passing check. Zero tool or approval events and no workspace diff or status changes on resume.

| Phase (UTC, 2026-11-20) | Elapsed | Model responses | Completed tools | Approvals | Reported input / output / total tokens |
|---|---:|---:|---:|---:|---:|
| Coding: 02:02:42–02:03:28 | 46 s | 4 | 3 (read, edit, check) | 2 | 1,608 / 184 / 1,792 |
| Resume: 02:03:58–02:04:03 | 5 s | 1 | 0 | 0 | 671 / 45 / 716 |

No compaction. Approval wait is included in coding wall time, not measured separately. Normalized cache counts were zero in the CLI trace. Remaining plan quota and monetary cost: unknown. Raw traces, account and session identifiers, and credentials are not published.

**Failure review:** The pinned baseline failed as expected. The Luna attempt had no model, broker, or resume failures. An earlier `gpt-6.2-sol` coding turn completed before the user requested Luna; it was not used as acceptance evidence. The Luna attempt used a separate untouched fixture, session and approvals. This is one live run, not a repeatability or cross-model comparison.
