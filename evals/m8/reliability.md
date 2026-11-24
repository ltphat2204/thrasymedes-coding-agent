# M8 reliability checks

This map links system cases to existing automated checks. Run the named tests with `go test`, `-count=1`, and `-v`, and retain the output privately with the tested revision, build digest, tool versions, and any trace references. A skipped check or an outstanding evidence gap keeps the case open.

CLI tests are in `./cmd/thras` unless a package is specified. To run the map against a clean archive of `HEAD` with the pinned TS-01 toolchain:

```sh
private=$(mktemp -d "$HOME/.thras-m8-reliability.XXXXXX")
node evals/m8/run-reliability.mjs "$private" "$TOOLS"
```

The runner records the tested source and reference build digest, per-package Go test events, and a case-by-case summary. The tests build their own CLI variants from the archived source, including the instrumented crash fixtures; the reference digest is not a hash of those test variants. A missing named test, required deadline subtest, skip, or test failure fails the run. Keep this development evidence separate from the final isolated build and product traces required for signoff.

| Case | Named checks | Observable evidence |
| --- | --- | --- |
| SYS-PROV-01 | `TestChatGPTDoesNotDispatchCallsWithPartialArguments` | Partial stream arguments do not execute a tool before the completed call. |
| SYS-PROV-02 | `TestChatGPTPlanRateLimitHonorsRetryAfterWithoutRetrying`, `TestChatGPTInterruptDoesNotReplayEarlierTool`, `TestCustomEndpointFailuresNeverReroute` | Bounded cooldown, a single inference attempt, pinned route, and earlier effects preserved without replay. |
| SYS-PROV-03 | `TestChatGPTPlanTextReportsUsageWithoutInferringQuota`, `TestRunReportsIncompleteResponseWithoutDispatchingAndRetainsUsage` | Reported tokens remain attributable. Quota and unavailable usage remain unknown. |
| SYS-PROV-04 | `TestChatGPTRegistrationsRequireExplicitSelectionAndIsolateCredentials`, `TestDirectCustomRouteRequiresDistinctCredentialsAcrossOrigins`, `TestCustomCodingFixture` | Explicit account selection, distinct custom origin credentials, and filtered provider data. |
| SYS-CODE-01 | `TestCodeModeLimitsAtProviderBoundary` | Model-visible results stay within 8 KiB and the local trace retains bounded call results. |
| SYS-CODE-02 | `TestM2BUG04IndependentGate`, `TestVerifyIsolation` in `./internal/infrastructure/codemode`, `TestCodeModeUnverifiedKeepsDirectTools`, `TestM6NestedSensitiveEditCannotSkipGate` | Inspect the actual backend and the denied operations. The fallback check uses an unavailable worker probe. |
| SYS-CODE-03 | `TestCancelWorker` in `./internal/infrastructure/codemode` | A cancelled loop terminates while the parent remains responsive. |
| SYS-CODE-04 | `TestCodeModePartialFailureAndExplicitReuse`, `TestCodeModeStopsWhileAwaitingApproval` | Preserve completed changes and report partial outcomes. Use `THRAS_TEST_M2_DEADLINE=1` for the actual 60-second approval deadline. |
| SYS-CTX-01 | `TestCompactionAttemptSurvivesReopenAndRetryUsesReferences` in `./internal/infrastructure/session`, `TestCompactionDoesNotRetryIdenticalInputOrDisturbFittingView` in `./internal/infrastructure/session` | Failed summaries and retry boundaries persist across reopen. |
| SYS-CTX-02 | `TestCompactCheckpointReopensWithVerbatimUserAndPairedTail` in `./internal/infrastructure/session` | Replay retains user text and paired tool calls and results. |
| SYS-CTX-03 | `TestM3BUG04IndependentGate`, `TestResumeFailsClosedOnConcurrentWriterOrTruncatedTail` | Crash effects remain on disk, resume waits for new input, and a truncated journal fails closed. |
| SYS-WS-01 | `TestWorkspaceCheckpointReviewAndUndo` | The original staged, unstaged, and untracked state survives undo. |
| SYS-WS-02 | `TestWorkspaceCheckpointChainAndAmbiguity` | A changed file blocks restore and retains subsequent user edits. |
| SYS-WS-03 | `TestManagedWorktreeStartsFromCommitAndResumesOnlyFromOriginalCheckout` | Worktree starts from the pinned commit without copying ignored local files. |
| SYS-GIT-01 | `TestM6GitBoundaryBeforeAnyProposal`, `TestM6OrdinaryCheckApprovalCannotOverrideGitBoundary` | Git-backed capability restrictions apply before approval. |
| SYS-GIT-02 | `TestM6CommitRefusesOverlapAndStaleProposals` | A changed reviewed patch invalidates the pending approval. |
| SYS-GIT-03 | `TestM6TwoTicketIndependentGate`, `TestRunBlocksEditsWithoutUsableInteractiveApproval`, `TestM6CommitDoesNotReplayRecordedStart` | Durable workflow gates and no unapproved edits in noninteractive mode. |
| SYS-LSP-01 | `TestLSPOptInAndUnavailableKeepOrdinaryTools`, `TestLSPStandaloneScopedNavigationAndCurrentDiagnostics`, `TestLSPCancellationReapsServerWithoutCleanResult`, `TestM4TS01IndependentGate` | Verify degradation, stale diagnostics, and cancellation, then run the real server with the [pinned TS-01 toolchain](../ts-01/README.md). |
| SYS-SUB-01 | `TestDelegatedChildModelAndToolLimits`, `TestDelegatedWriterCodeModeBoundaries`, `TestDelegatedExplorerDeadline` | Child scopes and limits apply. Use `THRAS_M7_DEADLINE=1` for the actual 45-second deadline. |
| SYS-SUB-02 | `TestDelegatedWriterLeaseSerializesIndependentCLI`, `TestDelegatedWriterCrashPreservesUnknownEdit`, `TestDelegatedExplorerStopNeverReplays` | Competing writers serialize, an interrupted effect survives without replay, and a fresh writer proves the released lease by publishing a separately approved edit. |
| M8-MEM-01 | `TestM5MemoryCannotGrantApproval`, `TestM5MemoryExplicitLifecycle` | Recalled text cannot authorize changes. Stale and out-of-scope evidence stays out of context. |

The map identifies regression checks for the catalog. Final-build evidence must still establish every catalog assertion, preserve inspectable traces, and record the environment. The single-user offline runner does not establish the separate grader isolation requirement.

## Pinned production trace evidence (partial)

Run the standalone LSP proof with the exact M8 signoff binary, a [pinned TS-01 toolchain](../ts-01/README.md), and a new owner-only directory outside the checkout:

```sh
private=$(mktemp -d "$HOME/.thras-m8-production-lsp.XXXXXX")
node evals/m8/prove-production-lsp.mjs "$PINNED_M8" "$TOOLS" "$private"
```

This uses a fresh plain copy of the TS-01 fixture and a local scripted provider. It runs the **production CLI**, not a Go test executable, with the real language server and again without a server on the executable path. It saves both JSONL streams, the advertised tool lists, the per-session journals, and a summary binding the CLI and trace digests.

- **SYS-LSP-01, navigation and fallback:** The pinned M8 executable passed on macOS with TypeScript 5.8.3 and Language Server 4.4.1. The real server returned one app-to-core definition, seven references spanning three packages, and zero diagnostics on the clean fixture. When the server was unavailable, LSP tools were not offered and an ordinary source read still worked. Owner-only index: `.thras-m8-production-traces.uvmUrG/recheck/production-lsp/summary.json`, SHA-256 `2f15538735d529e033eebc2d92abc4d5716e9be1b8975abcfd900039499a9db3`. Stale diagnostics and process cancellation are still only covered by the named test runs.
- **SYS-CTX-03, normal continuation only:** The pinned production CLI completed the public CTX-02 fixture in two processes. The resumed phase reopened the same journal with its prior prefix intact; the independent oracle accepted the two separately approved edits. Owner-only receipt: `.thras-m8-production-traces.uvmUrG/context/CTX-02/attempt.json`, SHA-256 `9e09a7189d1a8b1b31c9c354c9c163f3be438e80a49e7c47508f8b0e42992576`. This is a clean restart, not the required crash, concurrent writer, or truncated-journal evidence.

These are public-fixture offline traces; they do not qualify the private exact suite or clear the full per-case final-build trace gate.

## Development evidence

On macOS 26.6.2 arm64, Go 1.25.5 and Node.js 26.9.0, targeted checks on the M7-based development checkout passed for bounded provider cooldown, interrupted provider streams, account isolation, compaction and crash recovery, Code Mode worker verification and cancellation, memory, writer leases, interrupted child edits, worktree creation, and workspace restore. The BUG-04 and TS-01 independent gates passed. TS-01 used pnpm 10.22.0, TypeScript 5.8.3, and TypeScript Language Server 4.4.1.

The opt-in Code Mode approval deadline expired after 60.14 seconds without applying the edit. The opt-in delegated explorer deadline completed after 45.09 seconds. These runs are development evidence. The final-build evidence and separate-account grader isolation remain open.

A follow-up run passed 25 named provider, session, Git, memory, and delegation checks. The private test output is under `thras-m8-reliability.yuzVDF/tests.log`. A separate targeted run passed the mapped Code Mode, workspace, and LSP lifecycle regressions on the same development host.

The [BUG-04 recovery preflight](recovery-preflight.md) reran all 39 named checks on the pinned development candidate with no skips, including both real deadlines and the pinned TS-01 language server. Its record identifies the source, binary and private test log.

The expanded map passed all 43 named checks for the 20 system cases and memory check on a clean archive of `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`, with no skips. The full Go suite on the same code also passed 362 test and subtest events without skips; the real check timeout was 60.15 s, the real child deadline 45.16 s, and the pinned TS-01 LSP gate 4.61 s. The writer-crash check confirmed the interrupted edit was preserved, no action replayed, and a fresh writer acquired the lease and published its separately approved edit.

- Environment: macOS 26.6.2 arm64, Go 1.25.5, Node 26.9.0; TypeScript 5.8.3 and TypeScript Language Server 4.4.1.
- Reference CLI SHA-256: `2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125`.
- Owner-only run reference: `.thras-m8-completion-finish.upq4uH/reliability/summary.json` (SHA-256 `22d06924487768f7d3dfa6d90b4f49a3ca71c3ce5e8c0480f76bd9d79de6a48b`), alongside the named Go test logs. Retain independent product traces and rerun on the final signoff build.
