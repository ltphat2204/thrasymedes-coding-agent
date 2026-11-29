# TUI startup and saved routes — ticket graph

## Notes

Source: [approved working specification](spec.md). The user approved this seven-ticket vertical-slice breakdown and its blocking relationships. All tickets start `ready-for-agent`; no implementation or acceptance pass is claimed. The source specification is unchanged.

Each ticket includes its own production-entrypoint/independent-effect verification; ticket 07 reconciles the whole feature rather than postponing all testing until integration. Trusted persistence validation belongs in ticket 02 from the start, not in later hardening. No separate prefactoring ticket is required: ticket 01 introduces the pre-session startup seam as part of demoable behavior.

| Ticket | Blocking tickets | End-to-end outcome |
|---|---|---|
| [01 — Bare entry and pre-session setup](issues/01-open-tui-with-pre-session-setup.md) | None | Both TUI entrypoints reach chat or setup; setup has no session/provider effects. |
| [02 — API setup and safe default save](issues/02-complete-api-setup-and-save-default.md) | 01 | Complete API setup, preserve configuration, then open and reuse the exact route. |
| [03 — Remembered ChatGPT connection](issues/03-login-chatgpt-and-remember-connection.md) | 02 | Explicit pre-session login, independent credential persistence and deliberate route completion. |
| [04 — Trusted custom endpoint setup](issues/04-complete-trusted-custom-endpoint-setup.md) | 02 | Complete and reuse an existing trusted custom route without secret entry or provisioning. |
| [05 — Separate save and session actions](issues/05-separate-save-default-and-open-session.md) | 03, 04 | Save a future default or open a session independently across supported route types. |
| [06 — Pinned resume and explicit recovery](issues/06-preserve-resume-and-explicit-provider-recovery.md) | 02 | Defaults cannot reroute resume; failures cannot trigger fallback, replay or prompt retry. |
| [07 — Integrated verification and guidance](issues/07-verify-integrated-startup-and-update-guidance.md) | 05, 06 | Reconcile deterministic production evidence and user documentation for all six acceptance scenarios. |

Initial frontier: **01**. Once 02 is resolved, **03, 04 and 06** can proceed concurrently. Ticket 05 waits for both route-specific setup slices. Ticket 07 transitively depends on every preceding slice.

Acceptance source: [ATS M9.1](../../docs/spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes). Delivery source: [M9.1 milestone](../../docs/milestones/0013-tui-startup-and-saved-default-routes.md). Boundary decision: [ADR 0025](../../docs/adr/0025-separate-tui-setup-defaults-from-session-authority.md).

## Decisions-so-far

- The user approved seven tracer-bullet tickets with the dependencies shown above. Preserve the primary real-PTY seam and focused filesystem-race adapter coverage from the approved spec.
- Persisted credentials, default model routes and session pins remain separate; no ticket authorizes live provider operations, permission changes, a release or pilot activity.
- [01 resolved — Bare entry and pre-session setup](issues/01-open-tui-with-pre-session-setup.md#answer): Offline production PTYs verified fresh chat and side-effect-free setup for both entrypoints. The answer records the remaining line-oriented regression coverage gaps. Ticket 02 is now unblocked.

- [03 resolved — Remembered ChatGPT connection](issues/03-login-chatgpt-and-remember-connection.md#answer): Focused offline PTYs verified independent login persistence, exact restart pin, explicit account-drift repair, and cancellation drain. The answer records remaining coverage gaps.

- [04 resolved — Trusted custom endpoint setup](issues/04-complete-trusted-custom-endpoint-setup.md#answer): Offline production PTYs verified explicit trusted route selection, repair of competing defaults, exact restart pin, and ordinary CLI reuse. Both route-specific setup prerequisites for ticket 05 are now resolved.

- [05 resolved — Separate save and session actions](issues/05-separate-save-default-and-open-session.md#answer): Focused offline production PTYs verified independent save/open effects and shared CLI defaults. See the answer for evidence limits; ticket 07 owns cross-slice acceptance.

- [06 resolved — Pinned resume and explicit recovery](issues/06-preserve-resume-and-explicit-provider-recovery.md#answer): Production CLI/TUI retain the original pin after default changes; a loopback rejection fails once without fallback or replay. Focused offline integration tests passed; ticket 07 owns cross-slice acceptance.

- [07 resolved — Integrated verification and guidance](issues/07-verify-integrated-startup-and-update-guidance.md#answer): Reconciled offline acceptance evidence and updated source-build guidance. Focused production non-TTY and ordinary CLI regressions passed on the merge; see the answer for scope and limits.

## Fog

- No unapproved product questions are required to begin ticket 01. Implementation findings that would change the approved behavior must be raised explicitly rather than silently weakening the contract.
