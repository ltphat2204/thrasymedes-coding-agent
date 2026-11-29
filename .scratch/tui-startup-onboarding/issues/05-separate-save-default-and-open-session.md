# 05: Separate Save as default from Open new session

**What to build:** In the provider view, deliberately save a default for future invocations or open a new session without changing defaults. Both actions support the completed API, ChatGPT and trusted custom-route flows while preserving the current session's pinned identity.

**Blocked by:** 03 — Sign in to ChatGPT during setup and remember the connection; 04 — Complete setup for a trusted custom endpoint.

**Status:** resolved

**Traceability:** M9.1-AC-04/05/06; START-04/05/06; user stories 20, 24–30, 38–39.

- [x] Production PTYs expose clearly distinct Save as default and Open new session actions. Opening a selected route never implicitly saves it; saving a default neither opens a session nor repins the current one. Login alone remains independent of both.
- [x] For API, ChatGPT and trusted custom choices, verify the saved future default and current pin independently. Restart uses the deliberate default; a changed active ChatGPT identity is not silently substituted for the selected account.
- [x] Explicit invocation flags remain temporary and do not become defaults through startup or route switching. Ordinary non-overridden CLI resolution sees intentional shared default saves without changing CLI implicit-route and JSON/JSONL contracts.
- [ ] Later saves use the shared preserving, expected-version publication. Permission/trust/conflict/publication failure preserves the current controller/session and prior valid configuration, produces no false success and does not automatically retry or open a new session.
- [ ] Enforce idle-only actions and pending turn/account/cancellation-drain/save/session-transition/authorization interlocks. Repeated or queued key input cannot cause duplicate save/open effects or act on a stale selection; retain ownership and joined cleanup of existing session transitions.
- [x] Verify no transfer or persistence of auto-write, per-edit consent, commands or Git proposals when saving/opening. Default per-edit approval and protected nested/child/restore boundaries stay intact; saving does not advance a human gate.

## Answer

Merged ticket 05 at `4c36548` and verified the integration checkout offline. The focused production PTYs passed for independent API, custom and ChatGPT actions, shared CLI default resolution, stale-account refusal, save conflict without retry or open, pending-save cancellation, and preserving a successful save when opening fails. Provider idle-only and no-auto-write-inheritance regressions also passed. `go test` used a 65s timeout and an 85s outer deadline, with module fetching, checksum lookup and toolchain downloads disabled. No live providers or full suite were run. The unchecked criteria above retain the evidence limits noted below; ticket 07 owns cross-slice acceptance.

## Offline recovery evidence

- Recovered the dirty work at base `58e852c` without discarding changes; checkpoint `cec884a`. The first bounded run found ticket 06's production recovery PTY was waiting for the prior remote-verification disclaimer; restored that text and reran successfully.
- Production PTYs exercised distinct API/ChatGPT/custom actions, journal and config preservation, restarts, an active ChatGPT account change after review, and conflicting/queued keys during a blocked save. The shared CLI fixture used a later TUI save for JSONL resolution, including a temporary override followed by another ordinary invocation.
- Focused offline runs passed: provider/startup/recovery/account/workflow PTYs and provider default tests (`go test -timeout=65s`, shell deadline 85s); local commands/session selection/resume/auto-write regressions (60s/75s); dedicated API provider actions subtest (20s/30s). Module fetching and checksum lookups were disabled; provider fixtures were loopback only.
- Remaining evidence limits: the later-save PTY injects an expected-version conflict; permission/trust/publication failures are covered via shared save-path tests rather than reinjected individually from the provider view. Active turn, account drain, queued action, and workflow/session guards have focused regression coverage, not an exhaustive schedule test of every interlock. No live provider or full-suite run.
