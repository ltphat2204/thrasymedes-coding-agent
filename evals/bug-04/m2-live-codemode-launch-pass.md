# M2 issue 06 — Passing live Code Mode retest

**Result: passed on `390a08ac00876d0d12fce721a532951d4bf3f404`.** [Issue 06](../../.scratch/m2-code-mode/issues/06-fix-code-mode-worker-verification-during-live-inference.md) · [Diagnosis and earlier retests](m2-live-codemode-launch-retest.md) · [Deterministic M2 gate](m2-evidence.md).

- **Fixture:** Fresh BUG-04 v1 at `7fe4d463191f3d68f929ec4194f36838888a152a`, macOS 26.6.2 arm64, Go 1.25.5, Node v22.20.0. Before inference, the project check and independent verifier both failed on the expected pagination overlap.
- **Route:** `gpt-6-luna` over ChatGPT Responses, using the authorized included-plan registration with purchased credits off. No API key or fallback.
- **Trace:** The first saved script completed two brokered reads. The second saved script requested and applied one approved edit. Its only change was removing the one-item backstep in `pagination.cjs`. The tool's independent worker verification succeeded on both launches.
- **Approvals:** With the user's explicit permission to operate Terminal, the assistant inspected the full edit preview and entered approval through a real PTY only after confirming the change was limited to the pagination fix. The assistant separately reviewed and approved the configured `/usr/local/bin/node --test` invocation in the disposable workspace. The recorded direct check passed (exit 0).
- **Independent verdict:** The CLI completed (exit 0); `verify.mjs` run outside the agent workspace printed `BUG-04 verifier: PASS`. Only `pagination.cjs` changed, by one line. No manual patch repair or resume trial.
- **Metrics:** 2026-11-20 13:48:25–13:49:01 UTC, 36.0 s including approval waits. Four live model responses; 3,575 input / 265 output tokens (3,840 total, no cached input or reasoning tokens reported above zero). Remaining quota and monetary cost were unknown.

Raw transcripts, trace IDs, and registration details remain private. This is evidence for one model, one authorized route, and the tested macOS build.
