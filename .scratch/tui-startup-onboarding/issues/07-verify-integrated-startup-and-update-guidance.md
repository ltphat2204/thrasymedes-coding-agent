# 07: Verify integrated startup and update usage guidance

**What to build:** Demonstrate the complete startup/setup/default behavior through production entrypoints with retained deterministic evidence, and update user guidance to explain bare invocation, remembered sign-in, deliberate defaults and unchanged authorization boundaries.

**Blocked by:** 05 — Separate Save as default from Open new session; 06 — Preserve pinned resume and explicit provider recovery.

**Status:** ready-for-agent

**Traceability:** M9.1-AC-01 through M9.1-AC-06; START-01 through START-06; user stories 1–40, especially 40.

- [ ] Run the integrated real-PTY matrix for bare and explicit TUI entrypoints with API, ChatGPT and existing trusted custom routes, fake account/browser adapters and deterministic provider responses. Include first run, restart, saved default, explicit override, setup save/open failure, later separate save/open, resume and remote rejection.
- [ ] Verify actual trusted configuration, private credential metadata, journal inventory, account/route pins, process/lease/worktree effects and browser/catalog/inference counters independently of UI claims. Before completion, setup has no session/task or provider request unless the corresponding explicit account/catalog operation is selected; no secrets are emitted.
- [ ] Run focused filesystem adapter races, safe-creation/preservation/trust/permission/publication tests and PTY-observed failure cases. Validate late configuration/account changes and pending-operation interlocks rather than relying only on successful round trips.
- [ ] Regress help/root flags, ordinary non-TTY failure, line-oriented CLI implicit behavior and text/JSON/JSONL contracts. Run the relevant full deterministic suite, focused race and architecture-boundary checks; classify skips, timeouts and known baseline diagnostics honestly rather than counting them as passes.
- [ ] Verify ordinary/default auto-write scope, protected nested/child/restore actions, denied commands, distinct Git proposals, Stop cleanup and unknown/no-replay semantics remain unchanged. No setup/login/default choice implies tool authority or remote verification.
- [ ] Update installation/usage/reference guidance for bare `thras`, missing-credential setup, remembered ChatGPT access, environment-only API/custom credentials, saving defaults, explicit invocation choices and pinned resume. Explain failures and explicit repair without promising automatic retry or a remotely verified model.
- [ ] Record executable/revision/platform, scenarios actually run, independent effects and failure review against all six acceptance criteria. Synchronize the planned follow-up milestone and acceptance evidence without rewriting the historical alpha waiver or claiming live M9 acceptance.
- [ ] No real login, provider catalog/probe/inference, private evaluation, new release or pilot invitation is part of this ticket. Temporary test-executable evidence must not be presented as verification of a different retained release binary.
