# M9-07 — provider identity and explicit new-session routes

Status: implemented; deterministic offline verification only. No M9 live acceptance or release-binary signoff claimed.

## Scope and seams

Worktree `/tmp/thras-m9-07`, branch `m9/07-provider`, based on `cc96237` from `integration/m9-full-screen-tui`; `git merge-base --is-ancestor integration/m9-full-screen-tui HEAD` succeeded before changes. Read tracker, TDD skill/references, working spec, ticket 07, glossary, ADRs 0023/0024 and `/tmp/thras-m9-exploration.md`. Queried the existing Graphify graph first for ChatGPT management, pinned route and lifecycle implementations, then verified the relocated current usecase/presentation source. Graph is pre-refactor; no graph generated or modified.

Approved seams: production entrypoint and full-screen deterministic controlling PTY, isolated account/provider HTTP fixtures, and shared saved-session route evidence. Tests use isolated HOME/XDG directories, synthetic accounts, browser callback fixture and allowlisted loopback transport; no actual account, inference, credential or private evaluation operation. Production session Open/Turn/Tool Broker are exercised, not a second model loop or presentation approval bypass.

## Behavior

- `/provider` is registered via ticket 06's `localCommand` and `localView` seams, idle-only. It distinguishes the active saved ChatGPT account from the held session's pinned provider/endpoint/account/model. `Session.PinnedRoute()` exposes only these non-secret identity fields, not journal records, token material or credential fingerprints.
- Opening the view only reads local registration metadata. It does not fetch the live catalog, refresh credentials, probe tools, infer, select an account, or mutate an existing session.
- Type `chatgpt`, `openai`, or `endpoint:NAME`, press Enter, then type an explicit model ID and press Enter to create a **new** session. Endpoint names refer to existing configured routes; no credential provisioning. Shared Open validates the concrete route/model, with no fallback. Esc abandons selection. Invalid choice leaves the old controller/lease and invocation authority intact.
- The candidate is validated/acquired before releasing the old idle controller. The original journal is never rewritten. Fresh configuration deliberately omits Resume, SessionID, Saved and AutoWrite; new route selection starts in per-edit approval even if the former invocation was opted in. Selection alone never starts a turn or advances a human gate.
- ChatGPT selection binds to the active account displayed when opening the view, rechecks local selection before Open, and verifies the resulting pin before handing over. A stale account choice refuses instead of silently rotating identity. Shared resume still rejects account mismatch before refresh or inference, including with an ambient API key present.

## TDD and evidence

1. **Red:** `TestTUIProviderDistinguishesActiveAccountFromPinnedWithoutNetworkOrSecrets` reached production `/provider` and failed with `Unknown local command`. **Green:** added the view, narrow shared identity projection and shared management injection (the exact wiring agreed with parallel ticket 08).
2. **Red:** `TestTUIProviderSelectionCreatesPinnedSessionWithoutInheritingAutoWrite` failed waiting for `NEW session` against the read-only view. **Green:** explicit route/model form creates a separate session. The test proves saved provider=`chatgpt`, endpoint=`https://api.openai.com/v1`, account and model pin, no inference on selection, exclusive new ownership, unchanged original evidence, actual denied broker edit/unchanged workspace bytes, and pinned TUI resume.
3. **Red:** `TestTUIProviderRefusesAccountRotationAfterViewOpened` observed an unintended new session pinned to the externally changed account. **Green:** bind/revalidate the selected account and refuse stale form delivery. Original evidence/ownership remain intact; no remote operation occurs.
4. Additional production PTYs cover malformed/unknown endpoint refusal without fallback, Esc, preservation of the original invocation's auto-write grant after refusal (actual subsequent brokered edit), and idle-only provider navigation during an active turn. Mismatched TUI resume refuses before inference and leaves pinned history unchanged; terminal state is unchanged on refusal and restored on every normal exit.

Verification before integration reconciliation:

```text
go test ./cmd/thras -run '^TestTUIProvider' -count=3 -timeout=90s
PASS (all five provider PTY scenarios)
go test -race ./cmd/thras -run '^TestTUIProvider' -count=5 -timeout=180s
PASS (124.994s, no races)
go test ./internal -run 'Test.*(Architecture|PackageBoundar|Guard)' -count=1 -timeout=60s
PASS
go test ./cmd/thras -run 'Test(TUILocalCommands|TUISessions|TUISessionSwitch|ChatGPTResumeRejectsAnotherActiveIdentityBeforeRefreshOrInference)' -count=1 -timeout=90s
PASS
```

The macOS race build emitted the existing linker `LC_DYSYMTAB` warning; tests passed. Full suite is deferred to integration as requested; focused coverage includes production PTY lifecycle, route evidence, safety boundaries and race repetitions. ATS/milestones and the original working directory were not edited.

## Integration handoff

Ticket 08 owns shared `tui.Options{Management: ...}` wiring and account-action lifetime; ticket 07 uses exactly that seam, with isolated `provider.go` and `tui_provider_test.go`. Parallel ticket 08 is still in progress at this handoff; per the main agent, do not wait for it. When combining 08, add `m.accountAction != nil` to **both** `browseProvider` and `selectProvider` guards in `provider.go`, and verify provider selection cannot run while login/logout is pending. No such field/account flow exists on this branch's current integration base. Tickets 09/10 retain their own inspection/workflow files and dispatch entries.

Final self-review bounded route validation errors (one message, not an unbounded appended history) and preserved the same shared Code Mode capability verification/Git-boundary notice used at startup and session reopen. These are local capability checks, not model operations.

Additional focused verification:

```text
go test ./cmd/thras -run '^TestTUI' -count=1 -timeout=120s
PASS (10.716s; complete production TUI test group before final small review follow-up)

# Final review follow-up verification
go test ./cmd/thras -run '^TestTUI' -count=1 -timeout=120s
PASS (11.158s)
go test -race ./cmd/thras -run '^TestTUIProvider' -count=1 -timeout=90s
PASS (27.410s; same harmless macOS linker warning)
git merge --no-edit integration/m9-full-screen-tui
Already up to date (integration tip cc96237)
git merge-base --is-ancestor integration/m9-full-screen-tui HEAD
PASS
```

Implementation commits: `4eb1c3c` (feature/TDD) and `ebeb02d` (final review, tracker resolution). Final integration reconciliation was performed against the latest available integration tip; no conflicts or uncommitted source remained. Future ticket 08 merge guard addition remains the explicit integration handoff above.
