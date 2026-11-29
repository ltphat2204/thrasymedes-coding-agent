# M9-08 — local ChatGPT account actions

Status: complete (offline ticket verification only) · 2026-11-29

Sources: [ticket 08](issues/08-login-and-logout.md) · [working spec](spec.md) · [shared application ADR](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md).

## Recovered scope and implementation

Recovered the existing uncommitted work in `/tmp/thras-m9-08`, branch `m9/08-accounts`, based on integration `cc96237`. No original-worktree edits. The approved seam is the production TUI entrypoint through a controlling PTY, deterministic account/browser adapters at provider management, plus a forced identity swap through the real credential-store adapter. All fixtures use disposable HOME/config/state/workspace directories and local HTTP servers; no real browser, account, remote inference or private evaluation is used.

- `/login` starts the established browser sign-in through explicitly composed `Options.Management`. The UI stays responsive and reports waiting, success, error or cancellation. Adapter diagnostics/OAuth URLs/tokens are not rendered. Login never submits a chat task or changes the current session's pinned route.
- `/logout` renders the active identity and requires `y` on that exact current view. Enter does not confirm; `n` and Esc leave the account alone. Outcomes distinguish local disconnection, confirmed remote revocation, unconfirmed remote revocation, and a local error whose disconnection is not confirmed.
- Account work is asynchronous, with `accountAction` retained through cancellation and adapter drain. Active turns refuse both account commands before an account operation starts. While account work drains, submitted model prompts, session switching and further account changes are refused. Exit cancels and joins the worker before closing shared session resources/restoring the terminal.
- Consent is bound to identity twice: the UI rechecks just before dispatch, and the production adapter checks `expected` under the same credential flock as revocation/local mutation. `Accounts.Logout(ctx, expected)` and `Management.LogoutChatGPTAccount` carry this binding. CLI `LogoutChatGPT` deliberately passes an empty expected identity, preserving existing behavior.

## Behavior evidence

`cmd/thras/tui_accounts_test.go` exercises the production TUI run path:

| Ticket criterion | Observable evidence |
| --- | --- |
| Browser waiting/success/error/cancel | Controlled fake browser completion; secret-bearing errors suppressed; Esc/Ctrl-D/SIGTERM cancellation drains; restored terminal |
| Existing production composition | Existing scripted OAuth callback through the real executable composition/account adapter; fake access/refresh tokens absent from terminal |
| Exact logout consent | Reviewed identity visible; Enter/n/Esc produce no logout; one confirmed operation; local-vs-remote result text |
| Errors and stale identity | Confirmed/unconfirmed remote result, local failure, already-disconnected result, identity changed before dispatch |
| Atomic identity binding | Swap active registration **after the UI's final read**, immediately before calling the real credential-locked logout. Refuse, make zero revocation/discovery requests, retain replacement registration as active |
| No hidden turn/route mutation | Compare session journal bytes before/after account-only PTYs, including forced swap; unexpected inference endpoints refused |
| Active-turn refusal | Hold one deterministic stream active; both commands refuse with zero account operations; Stop terminates the original turn |
| Cancellation is not completion | Hold fake adapter drain after Esc; chat, sessions and account actions remain blocked; Ctrl-D does not exit until the test releases the drain barrier |

## TDD and recovery

Retained pre-interruption red traces demonstrate missing `/login` ([log](evidence/08-red-login.log)), missing `/logout` ([log](evidence/08-red-logout.log)), and the security regression where a swapped identity was wrongly disconnected ([log](evidence/08-red-identity-swap.log)). The atomic expected-account check fixes the last case; UI-only revalidation is insufficient.

Recovery found the newest exit/drain tracer still red: account cancellation was displayed as turn stopping on exit ([reproduced failure](evidence/08-red-exit-status.log)). The fix retains the account-specific pending status (`account cancellation pending · joining before exit`), short enough for the default 80-column status line. The test still proves process liveness at the drain barrier and successful restored exit only after release.

A pre-interruption broad race invocation exhausted its 180-second package budget ([recovered log](evidence/08-recovered-race-timeout.log)); it is not a passing gate. Current bounded account race and credential/CLI race commands below complete successfully. Darwin's race-link build prints `malformed LC_DYSYMTAB` linker warnings; there are no race reports.

## Fresh verification

Run from `/tmp/thras-m9-08` using `rtk proxy sh -c`:

| Command | Result / evidence |
| --- | --- |
| `go test ./cmd/thras -run '^TestTUIAccount' -v -count=1 -timeout 90s` | PASS, 2.668s; [account scenarios](evidence/08-accounts.log) |
| `go test -race ./cmd/thras -run '^TestTUIAccount' -count=3 -timeout 240s` | PASS, 119.988s; [three race repetitions](evidence/08-accounts-race.log) |
| `go test ./cmd/thras -run '^Test(TUI\|ChatGPT(Login\|Logout\|Registrations\|ResumeRejectsAnother\|Concurrent))' -count=1 -timeout 120s` | PASS, 15.196s; [existing TUI and CLI regression](evidence/08-tui-cli-regression.log). The actual shell regex uses unescaped alternation bars. |
| `go test -race ./cmd/thras -run '^Test(ChatGPT(LogoutClearsTokensAndStopsAnOpenConversation\|RegistrationsRequireExplicitSelectionAndIsolateCredentials\|ConcurrentCatalogAndInferenceShareRotatingRefresh)\|TUIResumeKeepsPinnedChatGPTAccountAndRefusesMismatchBeforeRequests)$' -count=1 -timeout 150s` | PASS, 63.183s; [credential/CLI compatibility](evidence/08-credential-cli-race.log). The actual shell regex uses unescaped alternation bars. |
| `go test ./internal -run '^TestPackageBoundar' -count=1 -timeout 60s` | PASS, 0.854s; [architecture/boundary guards](evidence/08-boundaries.log) |
| `go vet ./internal/presentation/tui ./internal/usecase/provider ./internal/infrastructure/provider ./cmd/thras` | PASS; [empty diagnostics log](evidence/08-vet.log) |
| `git diff --check` | PASS |

## Integration handoff and limits

Ticket 07 independently adds the same `Options.Management`/`m.providers` composition. Preserve one copy of that wiring when combining. Its fake `Logout` must accept the new expected-identity string. Provider/route selection and ticket-10 workflow mutation also need `accountAction != nil` busy guards on combination; ticket 08 owns the account worker, submitted-prompt/session guards and exit join. Do not let those actions overlap an account mutation or adapter drain.

After feature commit `7446c50`, ran `git merge --no-ff integration/m9-full-screen-tui` **in this branch only**. The integration ref still pointed to `cc96237`; Git reported `Already up to date.` No new merge commit or conflict, and no wait for other branches. The original integration worktree was not modified. `git merge-base --is-ancestor integration/m9-full-screen-tui HEAD` succeeds; the branch contains the latest observed integration head.

Full combined integration regression is deferred to integration, not claimed here. This ticket establishes deterministic offline account behavior, not live account success, M9 internal macOS real-task acceptance, release preflight or pilot authorization.
