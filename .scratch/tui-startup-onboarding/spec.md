# TUI startup, connection setup and saved model routes

Status: ready-for-agent

Revision: 1.0 · Implementation: planned · Test seam: confirmed by the user

## Problem Statement

A developer expects to run `thras` and start working, without memorizing the full-screen subcommand or repeating provider/model choices. Today, bare invocation shows CLI help, and the TUI opens a session before displaying any interface: missing route or credential prerequisites can prevent the developer from reaching provider selection or login at all. Provider selection opens a new session but does not save a default.

Remembering a login is different from choosing a default model route. Developers need both without accidentally switching the account, endpoint, model or billing path of an existing session. Setup must neither spend inference capacity nor overwrite unrelated configuration, leak credentials, or imply that locally available credentials have been verified by the provider.

## Solution

Make bare `thras` open the same TUI as `thras tui`. Open a fresh session when an explicitly saved default model route, or a valid explicit invocation route, satisfies local prerequisites. Otherwise show a setup interface before creating a session, with the composer disabled. Guide the developer through provider, account/credential prerequisites and model selection.

ChatGPT sign-in uses the existing browser flow and private credential store, so subsequent invocations can reuse the connection. API-key and custom-endpoint routes continue to obtain secrets from configured environment variables; setup explains missing prerequisites without accepting secret text. Completing initial setup saves the chosen default model route before opening a fresh session. Later, saving a default and opening a new session are separate explicit actions. Defaults do not repin existing sessions, transfer editing authorization, or cause automatic provider fallback or prompt retry.

## User Stories

1. As a developer, I want bare `thras` to open the full-screen interface, so that I do not need to remember a subcommand.
2. As a developer, I want `thras tui` to use the same startup behavior, so that the two entrypoints cannot drift.
3. As a developer, I want ordinary subcommands and help to retain their contracts, so that scripts and familiar CLI usage keep working.
4. As a script author, I want bare invocation without a TTY to fail with CLI guidance, so that it does not hang or silently select another execution mode.
5. As a returning developer, I want a usable saved default to take me directly into a fresh session, so that repeated setup is unnecessary.
6. As a developer, I want startup never to resume the latest session implicitly, so that another task's history, workspace or account is not selected accidentally.
7. As a first-time developer, I want setup to appear even when credentials are missing, so that I can configure the connection inside the TUI.
8. As a developer, I want the composer visibly disabled during setup, so that setup text cannot accidentally become a model prompt.
9. As a developer, I want no session or workspace writer resources created before setup completes, so that abandoned onboarding leaves no phantom session or task worktree.
10. As a developer, I want to select a provider, provider account and model, so that I know the complete route being chosen.
11. As a developer, I want an ambient API key alone not to count as a saved route choice, so that an implicit model or billing route is not selected without my confirmation.
12. As a ChatGPT user, I want an explicit Login action to launch browser sign-in, so that credentials are not entered in chat.
13. As a ChatGPT user, I want successful sign-in remembered across restarts, so that I do not log in on every launch.
14. As a ChatGPT user, I want normal credential renewal to remain bound to my saved registration, so that renewal does not silently select another account.
15. As a developer, I want logout, revoked authorization and unrenewable credentials handled explicitly, so that remembered login is not confused with permanent access.
16. As an API-key user, I want setup to explain the required environment configuration, so that I can connect without an unrelated ChatGPT login.
17. As a custom-endpoint user, I want to select an already trusted endpoint/account and its credential reference, so that onboarding does not provision or authorize arbitrary destinations.
18. As a developer, I want no API-key input field or secret persistence in route configuration, so that the new interface does not introduce another secret store.
19. As a developer, I want canceled or failed login to return to setup with my route draft intact, so that I can retry or choose differently without starting work.
20. As a developer, I want credential persistence independent from default-route persistence, so that successful login alone does not change my default model.
21. As a developer, I want exiting after login but before completing setup to retain the login and leave the old default unchanged, so that exit does not imply logout or route consent.
22. As a developer, I want Complete setup to save my selected default before opening chat, so that the next launch consistently uses my explicit selection.
23. As a developer, I want setup to remain visible when saving fails, so that I cannot mistake an unsaved selection for a durable default.
24. As a developer, I want unrelated providers, accounts, routes and settings preserved, so that saving a default cannot destroy existing configuration.
25. As a developer, I want untrusted, malformed or concurrently changed configuration rejected without overwrite, so that setup cannot bypass trust rules or lose another process's changes.
26. As a developer, I want a missing user configuration safely created when permitted, so that first-run setup works without manual boilerplate.
27. As a developer, I want saved defaults shared by new TUI and CLI sessions that do not explicitly override them, so that default means the same route in both presentations.
28. As a developer, I want explicit provider/model flags to apply only to that invocation, so that temporary experiments do not rewrite my defaults.
29. As a developer, I want route selection and Save as default to be separate actions in the provider view, so that opening a session does not silently change future sessions.
30. As a developer, I want saving a default not to replace the current session's pinned route, so that ongoing work retains its original identity.
31. As a developer, I want resume to use the saved session's pinned route rather than current defaults, so that changing defaults does not alter existing work.
32. As a developer, I want an unavailable or mismatched resume route to be refused without creating a replacement session, so that recovery cannot silently change identity or replay work.
33. As a developer, I want setup to distinguish local readiness from remote authentication and model compatibility, so that I understand what has and has not been verified.
34. As a developer, I want no automatic inference probe or catalog request during startup/setup, so that opening the interface does not make unrequested provider calls; explicitly requested catalog actions retain their existing semantics.
35. As a developer, I want provider rejection shown without automatic rerouting or resubmitting my instruction, so that I control retries, disclosure and costs.
36. As a developer, I want missing or broken saved defaults to lead to an explicit repair/selection surface, so that an error cannot trigger an implicit fallback or browser launch.
37. As a developer, I want account/setup operations to be cancellable and joined before exit, so that the terminal and private stores are not abandoned during mutation.
38. As a developer, I want account changes and default writes available only while idle, so that setup cannot race a turn or a pending authorization.
39. As a developer, I want setup, login, saving and session switching not to grant file, command or Git authority, so that onboarding does not weaken the Tool Broker.
40. As a maintainer, I want deterministic production-entrypoint tests and independent configuration/session evidence, so that this feature can be verified without real account changes, paid inference or false live-acceptance claims.

## Implementation Decisions

- Treat startup as presentation over shared application capabilities: entrypoint dispatch, local startup assessment, provider management, trusted default-route persistence and session open/resume. Keep one agent loop, credential store, route resolution policy and Tool Broker. The presentation must not parse journals or mutate credential/configuration files itself.
- Bare invocation means zero arguments. Help, non-TUI subcommands, flags and machine-readable CLI output remain compatible; do not route arbitrary root flags to the TUI. Both fresh TUI entrypoints require terminal stdin/stdout and give actionable line-oriented CLI guidance otherwise.
- Distinguish setup, account-operation pending, saving, session opening and ready-chat states. Setup has no session and no usable composer. Shared bounded metadata inspection may run without acquiring a session/writer lease or creating a managed worktree. Opening the UI, selecting fields and exiting setup create no task, turn or session journal.
- Resolve fresh startup from explicit invocation selection first, otherwise an explicitly saved default model route. Do not reinterpret an ambient API credential and implicit model as explicit saved selection in TUI startup. Existing line-oriented subcommands retain their implicit-default behavior; a deliberately saved shared default still affects them through ordinary route resolution. Invalid explicit selections remain explicit errors and are not replaced silently by a saved or implicit route.
- Assess local prerequisites only. A present credential is not proof of valid remote authentication, model access or tool compatibility. Do not initiate catalog requests, inference probes or inference during local startup assessment. Existing explicit catalog actions remain available; browser authorization requires explicit Login. Provider clients may retain their existing same-registration renewal behavior for subsequent explicit operations, never automatic account rotation.
- Use existing provider-specific management. ChatGPT Login launches browser consent and stores the registration/tokens through the existing private credential lifecycle, without logging raw OAuth details. Setup can select/identify the intended saved account explicitly; current active identity and pinned session identity remain distinct. API/custom credentials are environment-derived; show the variable/reference and fixed remediation guidance, never its value. No secret input field, new secret store or endpoint-provisioning wizard.
- Credential completion is independent of route completion. Login success may persist credentials even when onboarding is canceled later, but login success alone never saves a default or repins a session. Cancel/error returns to setup with non-secret draft selections retained. Account cancellation stays pending until the shared operation ends; exit cancels/joins before restoring the terminal. Nothing automatically logs out merely because setup is abandoned.
- Complete setup requires explicit endpoint/provider-account/model selection, locally available credentials and a successful durable default save. Disable duplicate submissions while an operation is pending. Only after save success may the shared lifecycle open a fresh session. A session-open failure after a successful save is shown as such: keep the saved default, do not report chat ready, retry automatically, or roll back credentials/configuration as if the save never happened.
- A default model route is a complete, non-secret route choice; it is not just a model name or the active account. Persist a representation that the shared resolver can consume for ChatGPT, direct OpenAI API and existing trusted custom routes. Preserve the distinction between the preferred account and a later changed active account: report a mismatch rather than silently rebinding the saved default. Existing valid user defaults remain usable; no destructive migration or automatic rewriting of old configuration.
- Reuse the trusted user configuration source and route-validation rules. Introduce the narrowest shared read/assess/save capability needed, with a non-secret reviewed route and expected configuration version/identity. The write must preserve unrelated settings/entries, reject malformed or untrusted input, detect intervening changes (including creation after a missing-file read), and publish atomically/durably under appropriate ownership/permissions. Refuse unsafe file types, links/ancestor replacement, oversize data and permission failures rather than truncating or following a workspace-supplied destination. Handle missing configuration through safe creation, not weaker trust validation. A conflict requires explicit reload/reselection, never last-writer-wins or partial clobbering.
- Save only the selected default binding and the minimum associated non-secret route declarations needed; do not repoint an existing alias used by other defaults/sessions to implement a different selection. Secrets stay in the existing credential store or environment. Preserve other provider/account/route declarations and unknown unrelated settings; if preservation cannot be guaranteed, refuse and explain rather than reserialize destructively.
- Initial Complete setup saves by its explicit action. Later, provider-view Open new session and Save as default are distinct actions. Opening a session does not save a default; saving a default neither opens a new session nor changes the current pin. Both require idle state and exclude pending turn, account, save, session-transition or authorization work. On later save failure, the current session remains intact and the old durable default is retained.
- Invocation route flags do not write defaults. Resume is a separate pinned-session path, not a setup-to-new-session fallback: unavailable route/account, busy ownership or incompatible state is refused before inference with no replacement journal or turn. Changing defaults does not replay tools, resolve a human gate or change historical/session-pinned identities.
- Keep shared per-edit approval as default. No saved login/default/route action persists or inherits auto-write, command consent, nested/child/restore authorization or Git approval. Explicit fresh-session invocation authorization remains subject to existing scope and is never inferred from setup or transferred to a different session. Existing Git-backed execution restrictions remain unchanged.
- Provider rejection during a requested turn remains a failed attempt with ordinary durable outcome/recovery rules. Offer explicit repair/selection/retry paths, but do not automatically open browser, change account/endpoint/model, run a probe, or resubmit the prompt. Avoid raw provider/OAuth errors that can expose secrets. Do not describe readiness, a saved default or a catalog entry as remote verification.
- Update maintained feature requirements, acceptance, architecture decision and milestone traceability as a post-alpha follow-up. Preserve historical alpha release evidence, M9 waiver and deferred live acceptance. This specification authorizes neither a live attempt nor a new release.

## Testing Decisions

- **User-confirmed primary seam: production executable entrypoints through a real PTY.** Exercise keyboard input, rendered behavior and process lifecycle, with deterministic provider wire responses and fake account/browser adapters at the existing management seam. The same application route resolver, credential lifecycle, configuration adapter and session lifecycle remain in use. Do not substitute reducer/render snapshots for end-to-end behavior.
- Observe external effects independently: trusted configuration before/after/reload, preserved unrelated settings, private credential metadata without secret output, session journal inventory, writer/worktree ownership and fake provider/browser request counters. Assert absence of effects before Complete setup as well as correct effects afterwards. Never record secret values as evidence; seeded canaries may be used only in isolated test stores.
- Cover both entrypoints, usable saved defaults, no default despite an ambient API credential, missing credential/account/model, invalid saved route, help/flag errors, explicit invocation override and restart persistence. Exercise ChatGPT, direct OpenAI API and an existing custom route. Verify CLI implicit behavior and JSON/JSONL formats remain unchanged; shared defaults influence only ordinary non-overridden resolution.
- Exercise setup/account states, cancel/error/success, saved credential reuse after restart, logout/revocation/unrenewable prerequisites, explicit account mismatch, pending-operation key input, exit/signal/resize and terminal restoration. Prove browser/catalog/inference counters stay zero unless an explicitly corresponding operation is chosen; remove any assumption that local readiness proves remote validity.
- Verify initial Complete setup saves before opening the session, a failed save blocks session creation, and a successful save followed by a failed session open retains the saved selection without a phantom chat or implicit retry. Check API/custom setup never accepts or writes secret text.
- Test later Save as default independently from Open new session: no pin mutation, no implicit opening/saving and no transfer of editing authority. Restart and compare account/endpoint/model pins; later active-account/default drift must not silently substitute another identity.
- Use the existing configuration/credential adapter test seam only for timing-sensitive filesystem cases not stable at PTY level: preservation, exact expected-version compare, competing saves, missing-file creation races, restrictive permissions, symlink/hardlink/unsafe ancestor replacement, malformed/oversize documents, partial write/rename failures and durable-publication error handling. A failed/competing save must not corrupt the file or any other setting; UI assertions alone are insufficient. A bounded subset of these failures must also be observed through the production setup interface.
- Exercise resume against changed defaults, account mismatch, busy ownership and unknown outcomes. Verify no new session, turn, gate decision, replay or inherited auto-write. Test non-TTY startup with ordinary subprocesses, not a PTY; expect a nonzero result and actionable CLI guidance without browser/network/session effects.
- Prior art: production TUI PTY input/review/Stop/resume and session-switch tests, fake browser/account flows and identity-race logout tests, route-pinning/custom-configuration trust tests, independent application-port tests, and artifact-bound offline safety harnesses. Keep deterministic development evidence distinct from a retained release executable and live acceptance. No real login, catalog, paid probe, live inference or private evaluation is needed for this specification's acceptance.

## Out of Scope

- A second agent loop, permission engine, event bus, journal format or credential store.
- Replacing the line-oriented CLI, routing arbitrary root flags to the TUI, or automatic resume of the latest session.
- TUI API-key entry/storage, custom endpoint or secret provisioning, OS keychain migration, and importing another agent's credentials.
- Automatically saving the last-used route, changing a current/resumed session's pin, provider/account rotation, hidden fallback or automatic prompt retry.
- Automatic catalog fetch, authentication/model probes, claims of remote credential validity, or background paid inference during startup.
- Automatic credential cleanup after canceled onboarding, destructive configuration repair, silently accepting concurrent writes or removing unrelated settings.
- Saving tool permissions or auto-write as defaults, weakening Git/task boundaries, or adding broader command access.
- Implementing tickets, publishing a new release, running live acceptance, or opening the developer pilot as part of this documentation task.

## Further Notes

The user confirmed all startup/account/default/error decisions and the production-PTY test seam. This is a new working item in the existing harness documentation context, not a separate product or a claim that the released alpha already implements onboarding. Detailed implementation tickets can be sliced from this ready specification separately.

Sources: [PRD PR-10](../../docs/spec/0001-go-coding-harness/prd.md) · [SRS SR-11](../../docs/spec/0001-go-coding-harness/srs.md#sr-11) · [FSD §7.4](../../docs/spec/0001-go-coding-harness/fsd.md#74-tui-startup-and-saved-default-routes) · [ATS startup acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes) · [M9.1 follow-up milestone](../../docs/milestones/0013-tui-startup-and-saved-default-routes.md) · [ADR 0025](../../docs/adr/0025-separate-tui-setup-defaults-from-session-authority.md) · [shared application decision](../../docs/adr/0023-share-the-application-and-tool-broker-between-presentations.md) · [auto-write boundary](../../docs/adr/0024-scope-session-auto-write-to-direct-edits.md) · [glossary](../../GLOSSARY.md).
