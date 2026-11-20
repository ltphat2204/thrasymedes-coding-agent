# 08: Select a provider account and model manually

**What to build:** Replace automatic round-robin assignment with explicit selection. For a new session, choose the active ChatGPT account or a named custom endpoint, then choose a model it serves. Keep multiple verified ChatGPT registrations locally so a developer can explicitly select one active account. The CLI never switches accounts, endpoints, models, or billing paths on its own.

**Blocked by:** None. Follows resolved issues [02 — ChatGPT lifecycle and resume](02-resume-the-pinned-chatgpt-session.md), [05 — Custom endpoint discovery and inference](05-run-a-model-on-a-custom-endpoint.md), and [06 — Round-robin assignment](06-round-robin-custom-sessions.md).

**Status:** resolved

- [x] Save multiple ChatGPT registrations with distinct, stable, non-secret labels and isolated credentials. Only an explicit user command selects the active account. Listing models, refreshing credentials, and making requests use only the selected account. Signing out revokes and clears the selected account’s credentials without affecting other registrations or automatically activating another account.
- [x] For new `run` and `chat` sessions, allow selection of the active ChatGPT connection or a named custom endpoint and a model scoped to that choice. Fetch the selected route’s live catalog independently of inference. If a custom endpoint doesn’t support listing, accept an explicit model ID. Selecting a DeepSeek endpoint never substitutes for a selected OpenAI route, even though the protocols are compatible.
- [x] Remove round-robin assignment and cursor updates. Selecting a legacy `round_robin` route explicitly or as a configured default fails before inference with a migration message: select a direct provider or endpoint and model instead. Never choose a member or fall back automatically. Leave old cursor files untouched.
- [x] Resume uses the saved account, endpoint, and model, including sessions created by the former pool. If a different ChatGPT account is active, stop before inference and tell the developer to switch manually to the original account. If the pinned route is unavailable, fail clearly. Limits and other errors never trigger automatic switching, retries on another route, or billing fallback.
- [x] Verify through offline CLI tests: two saved ChatGPT accounts with different catalogs, user-directed selection and credential isolation, refusal to resume with the wrong active account, explicit custom selection with and without catalog support, rejection of legacy pools without network or cursor writes, and resume of an existing custom session after removal of its former pool.
- [x] Update CLI help, README, ADR, and the M1 working spec, maintained spec, ATS and milestone together. Replace the round-robin acceptance scenario with explicit selection and legacy-resume coverage. Keep the previous acceptance evidence as historical evidence for its tested revision; do not present it as live verification of the new account-selection behavior.

[Parent spec](../spec.md) · [M1 milestone](../../../docs/milestones/0002-provider-management.md) · [ADR-0008](../../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md) · [OpenAI sign-in terms, §3.1](https://openai.com/policies/sign-in-with-chatgpt-terms/)

## Comments

This follow-up replaces the proposed same-provider pool validation. Manual selection is the goal; cross-model balancing, automatic ChatGPT account rotation, and splitting ChatGPT plan usage are out of scope. The historical [live BUG-04 Luna result](../../../evals/bug-04/live-chatgpt-luna-evidence.md) remains valid for the revision tested.

- Implemented in `7d1087c`. Offline recheck on that revision: `go test -count=1 ./...` passed (CLI package: 56.220 s), `go vet ./...` passed, and `node --test evals/bug-04/regression.test.mjs` passed all seven tests. The [account lifecycle tests](../../../cmd/thras/chatgpt_lifecycle_test.go) and [legacy route tests](../../../cmd/thras/custom_pool_test.go) cover the revised behavior. [Issue 09](09-verify-live-selected-chatgpt-account.md) records the separate live M1-AC-04 verification.
