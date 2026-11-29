# 06: Preserve pinned resume and explicit provider recovery

**What to build:** Reopen an existing session under its original route even after defaults change, and handle provider rejection without silently creating another session, changing identity or resubmitting an instruction. Make local readiness and later remote failure visibly different.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** resolved

**Traceability:** M9.1-AC-01/05/06; START-01/02/05/06; user stories 6, 28, 30–36, 38–40.

- [ ] Production CLI/TUI resume tests independently compare the saved pin against changed current defaults. Reopen retains endpoint/account/model and workspace ownership, starts no turn and does not create a replacement session, resolve a gate or adopt invocation route overrides.
- [ ] Busy ownership, unavailable configuration and account/credential mismatch refuse through the existing pinned-session path before inference. Do not turn a failed resume into fresh setup completion or a new-session fallback; keep useful safe guidance.
- [ ] Durable effects and unknown tool outcomes retain existing recovery semantics. Reopening never retries an applied or unknown action, performs implicit rollback, overwrites a sentinel user change or inherits a previous auto-write opt-in.
- [ ] A locally ready credential/model that is rejected by a deterministic provider produces the ordinary failed-attempt outcome with safe error information. Browser, catalog/probe and provider counters prove no automatic login, route/account/model change or prompt resubmission.
- [ ] Repair/selection/retry remains an explicit user action; setup and provider UI must not claim local prerequisites or catalog membership prove remote authentication, model access or tool compatibility. Do not expose raw OAuth/provider error data that can contain secrets.
- [ ] Explicit fresh-invocation authorization retains its existing scope, while switching/reopening does not transfer it. Preserve edit, command, nested/child/restore and Git gates, session/controller cleanup and non-TUI CLI contracts without introducing another recovery engine.

## Implementation evidence (for merger)

- Added a TUI failure notice directing users toward explicit route/account actions and a fresh instruction after reviewing the failure. The provider view labels remote authentication, model access and tool compatibility as unverified. No route-selection, provider transport, recovery or authorization engine changes.
- `TestStartupRecoveryProductionPinnedResume` builds `thras`, opens a custom session via PTY, changes the saved default to a different endpoint/account/model, and verifies production CLI and TUI still display the original pin. It checks competing ownership, conflicting overrides, missing credential and missing trusted route, unchanged journal bytes and inventory, no inherited auto-write on TUI reopen, and zero provider traffic. Explicit CLI workflow continuation remains unchanged; idle CLI resume and TUI reopen are not equivalent to explicitly requesting planning continuation.
- `TestStartupRecoveryProductionProviderRejection` runs the executable through a PTY against a loopback 401 with a raw-detail canary. It verifies one failed attempt, safe terminal and journal output, and no fallback, retry, catalog/probe, browser action, replacement journal or default write. Red first: the failed attempt had a safe diagnostic but lacked explicit recovery guidance.
- Focused startup/resume/provider/auto-write CLI tests and `go test ./internal/...` passed offline. Existing focused tests cover ChatGPT account drift with fake adapters, API credential mismatch, human gates, durable/unknown edits, sentinel preservation, and authorization boundaries. The two new tests also passed under `go test -race` (the test harness is race-instrumented, not its separately built production subprocess).
- Gaps: the full `go test ./...` attempt exceeded the 120-second bound; no full-suite pass is claimed. The new actual-binary wire rejection case covers a trusted custom route; it does not exercise live provider behavior or re-run every provider-specific rejection through the actual binary. No live provider activity was performed.

## Answer

Resolved with pinned resume unchanged and recovery made explicit. The production CLI and TUI retain the session's original endpoint, account and model after the default changes. Reopen and refusal checks leave the journal and session inventory unchanged and send no provider requests. A loopback 401 yields one safely reported failed attempt, without fallback or replay. The TUI points users to explicit route/account actions and a fresh instruction, and distinguishes local readiness from remote verification.

On the integration merge, `GOPROXY=off GOSUMDB=off go test ./cmd/thras -run 'Startup|Resume|Provider|AutoWrite' -count=1` and `GOPROXY=off GOSUMDB=off go test ./internal/...` passed. Durable/unknown outcomes, gates and authorization boundaries rely on existing focused regressions, not a new end-to-end replay of every case. The production rejection evidence is limited to the trusted custom route; no full-suite or live-provider pass is claimed. Cross-slice acceptance remains with ticket 07.
