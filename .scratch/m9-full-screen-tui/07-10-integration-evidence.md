# M9-07–10 — combined integration evidence

Status: offline integration verified; not M9 live acceptance or release preflight.

## Inputs and merge history

Original worktree `/Users/ltphat/Learn/Personal-Project/thrasymedes-coding-agent`, branch `integration/m9-full-screen-tui`, initially clean at `cc96237`. Environment: Go `go1.25.5`, Darwin arm64. Commands ran through `rtk` / `rtk proxy`.

Read tickets and branch evidence for [07](07-provider-evidence.md), [08](08-accounts-evidence.md), [09](09-inspection-evidence.md), and [10](10-workflow-evidence.md) before merging. Queried the existing Graphify graph for account-management relationships; it still describes pre-refactor paths, so verified current presentation/usecase/infrastructure sources directly. No graph changes.

Each requested head is retained as the second parent of a separate `--no-ff` merge:

| Ticket | Exact branch head | Integration merge |
| --- | --- | --- |
| 07 provider | `19e3013` | `a0fd1d9` |
| 08 accounts | `1c886f2` | `981f887` |
| 09 inspection | `71d3ad0` | `cded8ef` |
| 10 workflow | `84693b3` | `fe6d51f` |

All four heads pass `git merge-base --is-ancestor HEAD_OF_FEATURE HEAD`. No branch/worktree was deleted or pruned.

## Conflict resolution and safety review

- Retained every ticket/map entry, local command and message handler. `/provider`, `/login`, `/logout`, `/context`, `/trace [REFERENCE]`, `/agents`, `/workflow [RUN_ID]`, `/sessions`, and `/help` coexist.
- Unified identical `Options.Management` composition and kept exactly one `m.providers = options.Management`; retained provider configuration, saved-session reopen configuration, account cancellation and joined exit.
- Preserved both argument-bearing commands with exact-name/arity dispatch. Unknown slash commands remain local refusals, never model input or an effectful fallback. Extra `/workflow` or `/trace` arguments receive local usage errors.
- Retained all shared source ports and adapter wiring, including child inspection, guidance selection metadata, workflow state inspection and held commit resolution. Compared each feature's changed Go files against the integrated tree: only intentionally combined common files and the two guarded presentation files differ; isolated feature files remain unchanged.
- `Accounts.Logout(ctx, expected string)` remains the account port; the production adapter atomically binds consent under the credential lock. CLI passes empty expected identity as before. Audited implementations/fakes: the checked-out 07 head has no separate `Logout` fake to update; 08's `fakeTUIAccounts` and `swappingTUIAccounts` already accept/forward the expected string. The combined tree builds without an old-signature implementation.
- Added `m.accountAction != nil` to **both** `browseProvider` and `selectProvider`, and **both** `browseWorkflowRun` and `resolveWorkflowCommit`. Retained 08's submitted-prompt, browse/switch-session, further-account-action and exit-drain guards.

## Production PTY overlap regression

New `cmd/thras/tui_accounts_integration_test.go`, test `TestTUIAccountPendingCannotSwitchRouteSessionOrResolveWorkflow`, uses the production TUI entrypoint and existing deterministic account port fixture. Setup creates a real disposable Git repository, reviewed pending commit gate, and a distinct saved model-route session. No private journal parsing is added to presentation.

- Pending browser screen consumes route/session/workflow input without authorizing anything.
- Esc requests cancellation; a controlled account-adapter drain barrier deliberately prevents core completion. While this barrier is held, provider/session/workflow navigation, normal chat, and login/logout refuse. The provider guard refuses before even querying account registration.
- Both `/workflow` and `/workflow RUN_ID` are probed. An unknown workflow-like slash command remains a local refusal. Subsequent `ry` cannot become commit consent or a submitted turn.
- Independent assertions prove original controller exclusivity, byte-identical source/target journals, no newly created route-session journal, unchanged HEAD/index/work bytes, and unchanged gate identity/fingerprint/pending status.
- Only after releasing the core drain barrier do provider, saved-session and exact workflow-review views become available again. Merely opening the complete review still changes no journal/Git state.
- Exactly one fake browser operation and one post-completion local account query occur; no logout, inference or other unexpected provider/account call occurs. Synthetic credentials remain absent from terminal output, and terminal settings restore on exit.

Observed red traces: without the provider guard, `/provider` opened during account drain ([red provider log](evidence/07-10-red-account-overlap.log)); after adding that guard but before workflow exclusion, `/workflow` opened during drain ([red workflow log](evidence/07-10-red-workflow-overlap.log)). The final regression passes three normal repetitions and five race repetitions alongside the existing account-drain joined-exit tracer.

## Verification

All commands below are observed runs on the combined source tree, not inherited branch claims. Raw logs are under [evidence/](evidence/).

| Command | Result |
| --- | --- |
| `go test ./cmd/thras -run '^TestTUIAccountPendingCannotSwitchRouteSessionOrResolveWorkflow$' -v -count=3 -timeout=90s` | PASS, 6.412s. [Overlap green](evidence/07-10-green-account-overlap.log). |
| `go test ./... -count=1 -timeout=600s` | PASS, all packages; `cmd/thras` 203.875s. [Full suite](evidence/07-10-full-suite.log). |
| `go test -race ./cmd/thras ./internal/app -run 'TestTUI(Provider\|Account\|Inspection\|Workflow\|LocalCommands\|Sessions\|SessionSwitch)\|Test(HeldSession.*Inspection\|ChildInspection\|SessionInspectionAPI\|HeldWorkflowCommit)' -count=1 -timeout=480s` | PASS, 195.312s / 6.429s. [Combined race](evidence/07-10-combined-race.log). Actual shell regex uses unescaped alternation bars. |
| `go test -race ./cmd/thras -run '^TestTUIAccount(PendingCannotSwitchRouteSessionOrResolveWorkflow\|CancellationPendingBlocksTurnsSwitchingAndExitUntilJoined)$' -count=5 -timeout=240s` | PASS, 66.608s. [Five-repeat overlap race](evidence/07-10-overlap-race.log). Actual shell regex uses an unescaped alternation bar. |
| `go test ./internal -run 'Test.*(Architecture\|PackageBoundar\|Guard)' -count=1 -timeout=120s` | PASS, 1.137s. [Boundaries](evidence/07-10-boundaries.log). Actual shell regex uses unescaped alternation bars. |
| `go vet ./...` | FAIL: exactly eight known unkeyed composite-literal diagnostics in unchanged `internal/infrastructure/codeintel/results.go`, `internal/infrastructure/session/workspace.go`, and `worktree.go`. [Default vet](evidence/07-10-vet.log). No out-of-scope fixes. |
| `go vet -composites=false ./...` | PASS, exit 0 / no diagnostics. [Restricted vet](evidence/07-10-vet-no-composites.log). Not a clean default-vet claim. |
| `git diff --check cc96237 -- . ':(exclude).scratch/m9-full-screen-tui/evidence/**'` | PASS; raw terminal/historical evidence logs excluded. |
| `git diff --name-only cc96237 -- '*.go' \| xargs gofmt -l` plus new regression file | PASS; no unformatted Go files. |

Darwin race linking emits the pre-existing `LC_DYSYMTAB` warning; no race reports. Default vet's three files have an empty diff against `cc96237`.

## Limits and remaining acceptance

No live inference, real account/browser operation, public/private evaluation run, pinned release-build preflight, milestone scope change or pilot authorization. `go test ./...` includes deterministic tests in evaluation-related packages; it is not a benchmark/private-evaluation execution. Tests use disposable state/workspaces, loopback fixture servers and synthetic account data. Tickets 11/12 and [M9 acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui) remain separate. All M9 feature worktrees are retained.
