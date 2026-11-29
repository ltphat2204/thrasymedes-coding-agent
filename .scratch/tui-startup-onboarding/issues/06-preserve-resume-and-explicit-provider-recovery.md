# 06: Preserve pinned resume and explicit provider recovery

**What to build:** Reopen an existing session under its original route even after defaults change, and handle provider rejection without silently creating another session, changing identity or resubmitting an instruction. Make local readiness and later remote failure visibly different.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** ready-for-agent

**Traceability:** M9.1-AC-01/05/06; START-01/02/05/06; user stories 6, 28, 30–36, 38–40.

- [ ] Production CLI/TUI resume tests independently compare the saved pin against changed current defaults. Reopen retains endpoint/account/model and workspace ownership, starts no turn and does not create a replacement session, resolve a gate or adopt invocation route overrides.
- [ ] Busy ownership, unavailable configuration and account/credential mismatch refuse through the existing pinned-session path before inference. Do not turn a failed resume into fresh setup completion or a new-session fallback; keep useful safe guidance.
- [ ] Durable effects and unknown tool outcomes retain existing recovery semantics. Reopening never retries an applied or unknown action, performs implicit rollback, overwrites a sentinel user change or inherits a previous auto-write opt-in.
- [ ] A locally ready credential/model that is rejected by a deterministic provider produces the ordinary failed-attempt outcome with safe error information. Browser, catalog/probe and provider counters prove no automatic login, route/account/model change or prompt resubmission.
- [ ] Repair/selection/retry remains an explicit user action; setup and provider UI must not claim local prerequisites or catalog membership prove remote authentication, model access or tool compatibility. Do not expose raw OAuth/provider error data that can contain secrets.
- [ ] Explicit fresh-invocation authorization retains its existing scope, while switching/reopening does not transfer it. Preserve edit, command, nested/child/restore and Git gates, session/controller cleanup and non-TUI CLI contracts without introducing another recovery engine.
