# 04: Complete setup for a trusted custom endpoint

**What to build:** Choose an already trusted custom endpoint/account, supply its model choice and use its existing environment credential reference. Complete setup saves that exact default and opens a fresh session, without provisioning destinations or asking for secrets in the TUI.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** resolved

**Traceability:** M9.1-AC-02/03/04/05; START-02/03/04; user stories 10, 16–18, 22–28, 33–34, 36.

- [x] Production PTYs demonstrate initial selection, Complete setup, durable save and restart reuse of the exact trusted endpoint/account/model, with independent configuration and session-pin evidence.
- [x] Display non-secret configured choices and credential-reference guidance only. Missing credentials or ambiguous/disabled/unavailable choices keep setup explicit; never offer secret input/storage, authorize an arbitrary endpoint or silently choose another account.
- [x] Keep existing endpoint-origin/protocol/credential-isolation trust validation and direct-route constraints. Reject unsupported legacy pool selections rather than following members, writing cursors, migrating destructively or falling back.
- [x] An explicit model identifier remains usable under existing route validation without an automatic catalog request. Local readiness neither contacts the provider nor claims authentication or tool compatibility; any catalog operation remains an explicit existing action.
- [x] Saving preserves unrelated settings and existing endpoint/account/route aliases, including aliases already referenced elsewhere. Do not repoint another binding merely to store the new default; use ticket 02's safe, preserving, conflict-aware publication.
- [x] Exercise missing credential, invalid/disabled selection and safe save failure through the TUI, plus deterministic successful ordinary CLI consumption of the saved default. Errors create no phantom session, leak no secret and grant no tool authority; API setup remains compatible.

## Implementation handoff

- `model.custom_default` records the complete custom pin inline (canonical endpoint identity, configured account, model). Existing declarations and aliases, including a referenced YAML anchor, are left in place. The reviewed credential reference is checked before publication; the pin uses the current credential of that same configured account under existing route trust rules.
- The production PTY test in `cmd/thras/tui_startup_custom_test.go` failed before listing/selection existed and passed after completion was implemented. A second red/green verified refusal if the configured credential reference changed before review. PTYs cover explicit account confirmation, missing credentials, disabled/ambiguous accounts, rejected origins and legacy pool aliases, save conflicts, and fresh restart. Independent evidence checked config preservation, journal headers, disabled composer, per-edit approval even with `--auto-write` on setup, and zero browser/provider requests before an explicit command. The same production binary then consumed the saved default in ordinary JSONL `run` against loopback.
- With integration tip `7f793a6` merged locally, `go test ./internal/...`, the focused startup/custom CLI tests, and race runs for the startup PTY harness, provider adapter and session runtime passed. The production subprocess itself is not race-instrumented. `go test ./... -timeout 4m` reached the package deadline while running `TestWorkspaceInterruptedEditAndUndo`; that test passed in the focused rerun. No full-suite pass is claimed.
- Ticket 02's publication tests cover timing-sensitive filesystem failures; ticket 04 reuses that adapter and verifies a detected external config change through the UI. The existing lock/atomic replacement limitations still apply. No live provider calls or release-artifact verification were performed; local readiness does not verify remote authentication or tool support. Post-setup Save as default/Open new session belongs to ticket 05.

## Answer

Resolved on integration with tickets 03 and 06 preserved. Custom setup uses an explicitly confirmed trusted account and model, saves the exact pin, and opens a fresh session without inheriting auto-write. All three setup saves use the same YAML rewrite and remove competing defaults without changing unrelated settings. The trusted loader detects competing defaults; implicit startup requires explicit repair, while explicit selections and pinned resumes do not depend on the default.

With Go dependency fetching disabled, `go test ./internal/...`, the focused startup/custom/ChatGPT/recovery CLI selection, focused startup PTYs under `-race`, and full provider/session-runtime package race tests passed. The production custom PTY starts with competing defaults, checks the warning, replaces them with a single custom default, verifies restart and ordinary CLI reuse, and checks the retained declarations and alias. Provider tests exercise all default pairs and each save kind's shared rewrite.

No full `go test ./...` pass is claimed. The race-enabled PTY harness does not race-instrument the spawned production binary. No live login, provider calls, or release-artifact verification was performed. The save guarantees remain scoped to ticket 02's publication model; ticket 05 owns separate save/open actions, and ticket 07 owns combined acceptance.
