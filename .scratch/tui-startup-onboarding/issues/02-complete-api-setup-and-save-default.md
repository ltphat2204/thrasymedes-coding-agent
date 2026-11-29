# 02: Complete API setup and safely save a default model route

**What to build:** Choose the direct OpenAI API route and model using an environment-provided credential, explicitly complete setup, and enter a fresh session only after the default has been saved. The next invocation reuses that exact route through the shared resolver without damaging other configuration.

**Blocked by:** 01 — Open the TUI with pre-session connection setup.

**Status:** resolved — merged `a1ba4e9` into `feat/tui-startup-onboarding` (`cadf442`) and verified offline under the maintainer-approved concurrency scope.

**Traceability:** M9.1-AC-02/04/05; START-02/04/05; user stories 10–11, 16, 18, 22–28, 38–39.

- [x] A production PTY demonstrates API setup from missing configuration through explicit provider/account/model selection, successful Complete setup and fresh chat. Independently verify a durable, complete non-secret default before session creation; after restart both TUI entrypoints use the saved endpoint/account/model.
- [x] Use the environment credential only. Explain the required variable/reference when missing; do not offer secret text input or serialize credential values in route configuration, UI or session output. Credential presence is not remote validation; no automatic provider request occurs.
- [x] Implement the narrow shared read/assess/save contract with reviewed non-secret selection and expected configuration identity/version. Configuration persistence remains in trusted adapters, not presentation. Safe creation of missing configuration retains ownership, permissions and outside-workspace trust rules.
- [x] Preserve unrelated and unknown settings, providers, accounts, aliases and routes. Add only the minimum non-secret binding/declarations needed; never repurpose another alias. Ordinary non-overridden CLI route resolution can consume the saved API default while retaining its existing implicit-default behavior and output formats.
- [x] Focused adapter tests cover atomic/durable publication, existing-file change detection through the final expected-version check, serialization of cooperating Thras saves, and atomic no-clobber creation even if another writer creates the file after the final check. A detected conflict requires explicit reload/reselection, not silent overwrite or retry. Reject malformed/oversize documents, unsafe symlink/hardlink/file/ancestor changes, untrusted ownership, permissions and write/publication failures without corrupting other settings.
- [x] Drive a bounded subset of save failures through the production PTY: stay in setup, show safe actionable failure, report no success and create no session. If save succeeds but session open fails, retain the saved default and report the distinct open failure without rollback, false chat readiness or automatic retry.
- [x] Disable duplicate Complete submissions and conflicting operations while saving/opening. Setup/default persistence conveys no edit, command or Git authority and stores no auto-write preference; existing shared authorization remains authoritative.

## Implementation notes (offline)

- Direct API setup selects the fixed Responses endpoint and `env:OPENAI_API_KEY` account, then reviews the model before **Complete setup**. The adapter replaces only the default binding (`model.openai_default`), leaving existing aliases and unrelated settings in place. CLI and TUI use the same resolver.
- Verification uses the production executable in real PTYs, plus filesystem adapter tests for preservation, version conflicts, competing saves, unsafe destinations, and publication failures. Explicit CLI turns in tests use a loopback fixture, not a provider.
- Concurrency limit: the home-directory lock serializes cooperating Thras saves; existing-file atomic replacement is not compare-and-swap. Only writers ignoring the lock can race the final check and rename. Missing-file publication cannot replace a competing creation. A post-rename sync failure is reported as uncertain durability and does not open chat. See [ADR 0025](../../../docs/adr/0025-separate-tui-setup-defaults-from-session-authority.md).
- Offline evidence on macOS arm64, Go 1.25.5: `TestTUIStartupProduction` passed; the provider suite and sessionruntime suite passed, and `TestAPIDefault*` passed three times with `-race`. The broader `cmd/thras` run reached its 75-second timeout in `TestRunAppliesOnlyTheReviewedEditAndContinues`; that test passed in isolation. No full CLI suite pass or live provider acceptance is claimed.
