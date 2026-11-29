# 03: Sign in to ChatGPT during setup and remember the connection

**What to build:** Explicitly sign in to ChatGPT before a session exists, choose the intended account and model, complete setup, and reopen later without signing in again when the saved connection remains usable. Keep remembered access separate from the default route and session identity.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** resolved

**Traceability:** M9.1-AC-02/03/04; START-02/03/04; user stories 10, 12–15, 19–23, 33–34, 37–38.

- [ ] Through production PTYs and deterministic fake account/browser adapters, Login alone invokes the existing browser sign-in flow. Success persists credentials in the existing private store; do not introduce another secret store, raw OAuth diagnostics or credential-bearing setup/session text.
- [ ] Explicit account/model selection and Complete setup save a complete non-secret ChatGPT default before session open. Restart reuses the intended registration and exact route. A later changed active account is a mismatch to repair explicitly, never silent default rebinding or account rotation; keep existing valid user defaults readable.
- [ ] Login success alone does not save/change the default, repin a session or create a journal/turn. Abandoning setup after successful login retains the connection and leaves the previous default unchanged; it does not automatically log out.
- [ ] Cancel/error returns to setup with non-secret draft choices intact and no inference. Credential absence, logged-out/revoked/unrenewable access and identity mismatch have safe explicit remediation. Local assessment does not make a catalog/renewal/probe/inference call; existing same-registration renewal semantics for subsequent explicit operations remain intact.
- [ ] Pending login/cancellation excludes conflicting submission, save and route/session operations. Cancellation remains pending until shared account completion; exit/signals cancel and join before terminal restoration, without abandoned credential mutation or false ready state.
- [ ] Seed isolated credential canaries and verify no leak in rendering, route configuration or session output. Exercise success, failure, cancellation, persistence/restart, identity drift and drain/exit through fake adapters; no real login or provider network access is required.
- [ ] Preserve the API setup and safe persistence behavior from ticket 02. Remembered login/default selection must not authorize edits, commands, Git, nested or child actions, or transfer auto-write.

## Comments

Implemented on `feat/tui-startup-03`; left claimed for the merger. `F2: Login` uses existing browser management and credential storage. Enter confirms the displayed active registration, then the model, then completion. Selecting a different archived registration uses the existing explicit `thras accounts use` command; setup does not rotate it. `model.chatgpt_default` binds the exact registration and model to the fixed Responses endpoint. Existing alias-based defaults still resolve as before. Setup saves through the same trusted compare-and-publish path as the API default, and opens without editing grants.

Offline verification after incorporating 06: targeted production PTYs covered real setup entrypoint with scripted browser/OAuth, independent login persistence, no pre-completion journals, failure retaining a reviewed draft, cancellation and input exclusion, Ctrl-D/SIGTERM cancellation and terminal restoration after adapter drain, restart, account drift, and credential canaries. Ticket PTYs passed under `-race`; the startup/account/ChatGPT/recovery selection and `go test ./internal/...` passed. An earlier full `go test ./...` attempt exceeded the command budget; a 210-second retry used the pre-fix cancellation test (which had a drain/input synchronization race) and timed out during the production startup test build. No passing full-suite run is claimed. No live activity. Logged-out and revoked/renewal behavior uses existing local and lifecycle coverage; a dedicated startup PTY matrix for every expired/revoked credential state is not included.

## Answer

Resolved on integration. Explicit setup login remembers the connection without creating a session or saving a default. Completing setup saves the selected registration and model; restart reuses that exact pin, and active-account drift requires explicit repair.

`GOPROXY=off GOSUMDB=off go test ./cmd/thras -run '^(TestStartupChatGPT.*|TestTUIStartupProduction|TestStartupRecoveryProduction.*)$' -count=1 -v` passed on the merge. The ChatGPT PTYs run the production CLI entrypoint with fake account/browser adapters and cover remembered login, restart, drift, credential canaries, failed login with draft preservation, and cancellation/drain on Escape, Ctrl-D and SIGTERM. The production-binary startup and recovery PTYs also passed, including API setup and safe-save regressions.

The login-only PTY proves an absent default remains absent; it does not separately seed and compare a pre-existing default. There is no exhaustive expired, revoked or unrenewable credential PTY matrix, or new PTY exercising every authorization gate. No full-suite pass, live login, or live provider activity is claimed. Integrated acceptance remains with ticket 07.
