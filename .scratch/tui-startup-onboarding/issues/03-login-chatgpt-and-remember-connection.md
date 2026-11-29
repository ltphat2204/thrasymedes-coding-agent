# 03: Sign in to ChatGPT during setup and remember the connection

**What to build:** Explicitly sign in to ChatGPT before a session exists, choose the intended account and model, complete setup, and reopen later without signing in again when the saved connection remains usable. Keep remembered access separate from the default route and session identity.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** ready-for-agent

**Traceability:** M9.1-AC-02/03/04; START-02/03/04; user stories 10, 12–15, 19–23, 33–34, 37–38.

- [ ] Through production PTYs and deterministic fake account/browser adapters, Login alone invokes the existing browser sign-in flow. Success persists credentials in the existing private store; do not introduce another secret store, raw OAuth diagnostics or credential-bearing setup/session text.
- [ ] Explicit account/model selection and Complete setup save a complete non-secret ChatGPT default before session open. Restart reuses the intended registration and exact route. A later changed active account is a mismatch to repair explicitly, never silent default rebinding or account rotation; keep existing valid user defaults readable.
- [ ] Login success alone does not save/change the default, repin a session or create a journal/turn. Abandoning setup after successful login retains the connection and leaves the previous default unchanged; it does not automatically log out.
- [ ] Cancel/error returns to setup with non-secret draft choices intact and no inference. Credential absence, logged-out/revoked/unrenewable access and identity mismatch have safe explicit remediation. Local assessment does not make a catalog/renewal/probe/inference call; existing same-registration renewal semantics for subsequent explicit operations remain intact.
- [ ] Pending login/cancellation excludes conflicting submission, save and route/session operations. Cancellation remains pending until shared account completion; exit/signals cancel and join before terminal restoration, without abandoned credential mutation or false ready state.
- [ ] Seed isolated credential canaries and verify no leak in rendering, route configuration or session output. Exercise success, failure, cancellation, persistence/restart, identity drift and drain/exit through fake adapters; no real login or provider network access is required.
- [ ] Preserve the API setup and safe persistence behavior from ticket 02. Remembered login/default selection must not authorize edits, commands, Git, nested or child actions, or transfer auto-write.
