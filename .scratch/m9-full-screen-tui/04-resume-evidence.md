# M9-04 — ID-based resume and no-replay evidence

Status: complete (offline deterministic ticket verification only)

## Scope and implementation

`thras tui --resume SESSION_ID` opens the existing session from its original workspace through shared `session.Open`, retaining its journal lease, workspace identity, provider/account/model route, and project-check binding. It does not invoke a turn, resume an adaptive workflow, or resolve a human gate. Provider and model overrides are still checked by the shared lifecycle; another controller receives the existing lock/busy diagnostic rather than taking over.

The opening transcript shows the shared route and workspace. Shared `UnknownOutcomes` supplies explicit tool name, durable start ID, affected path when available, and the missing-result warning. It asks the developer to inspect the workspace and provide a fresh instruction; it never infers success, retries, rolls back, or scans/decodes journals in presentation. Unknown outcome discovery happens before any turn worker runs.

Changed production file: [`internal/presentation/tui/run.go`](../../internal/presentation/tui/run.go). All resume coverage is separate in [`cmd/thras/tui_resume_test.go`](../../cmd/thras/tui_resume_test.go); ticket 03 owns `model.go` and Stop-specific tests.

## Approved seam and observable evidence

Production CLI/TUI entrypoints in subprocesses, with real PTYs, application lifecycle, Tool Broker, private durable journals, workspace files, and terminal restoration. External provider/account HTTP endpoints are deterministic local fixtures behind the existing allowlisted test transports. No real inference, account actions, private evaluation inputs, or live acceptance were used.

| Test | Observable result |
| --- | --- |
| `TestTUIResumeCLIIdentityRouteAndContinueInCLI` | CLI → TUI → CLI keeps the session ID and saved nondefault model; both presentations restore prior conversation. Opening alone makes no request or journal append; exactly one request per new instruction. Workspace is displayed unchanged. |
| `TestTUIResumeRefusesBusyCLIControllerWithoutTakingOver` | TUI refuses an already-held CLI lease without appending or disturbing the owner. Once released, TUI opens; CLI then refuses the TUI-held lease. Idle handoff leaves the journal unchanged. |
| `TestTUIResumeDoesNotResolveOrAdvanceHumanGate` | Both pending and already-approved-but-not-started alignment gates survive idle TUI reopen byte-for-byte. Zero inference; CLI inspection retains status and exact fingerprint. |
| `TestTUIResumeRefusesWorkspaceRouteCredentialAndCheckDrift` | Different workspace, model, provider, explicit endpoint, OpenAI credential, and configured check are refused before raw mode/turn dispatch, with no journal append. |
| `TestTUIResumeKeepsPinnedChatGPTAccountAndRefusesMismatchBeforeRequests` | Scripted ChatGPT session reopens idle without contacting provider, then continues with the original model and credential. Explicitly selecting a different scripted account causes refusal before inference/refresh/catalog access or journal append. |
| `TestTUIResumeDurableEditPreservesUserSentinelWithoutReplay` | SIGTERM after the provider has received a real approved edit result; overwrite the file with a developer sentinel; reopen and then give a fresh summary instruction. Sentinel survives; exactly one original tool start, completion, and edit intent remain; CLI can reacquire the same session. |
| `TestTUIResumeMissingEditResultIsUnknownAndNeverReplayed` | Construct a valid crash-window prefix through the original durable tool start, retaining the actual effect, then add a developer sentinel. Reopen reports explicit unknown tool/start/path/missing result and inspection guidance. No inference, journal append, retry, rollback, or file effect. CLI reports the same unknown after lease release. |

Successful full-screen cases assert alternate-screen exit, cursor/bracketed-paste restoration, and exact pre/post terminal state. Open refusals assert terminal state is unchanged.

## Red → green recovery

The recovered uncommitted implementation, tests, and original red logs were preserved. Original tracer failures:

- [`04-red-resume.log`](evidence/04-red-resume.log): production TUI rejected `--resume` at usage parsing.
- [`04-red-unknown.log`](evidence/04-red-unknown.log): ID reopen worked, but missing results were not reported.

The recovered `run.go` implementation makes both green. Remaining tests add regression coverage of existing shared lifecycle invariants at the same approved production seam; no second orchestration or authorization policy was added.

## Verification

Platform: Go `go1.25.5`, `darwin/arm64`; actual macOS PTYs, 80×24 initial viewport. Initial verification base: `e161141439de4f5431c17b59a2c49f8bf01f2fb0` plus this ticket's worktree changes.

- `go test ./cmd/thras -run 'TestTUIResume' -count=10 -v -timeout=120s` — PASS, all seven tests on each of ten runs, 18.339s. [Log](evidence/04-green-resume-repeat.log).
- `go test -race ./cmd/thras ./internal/presentation/tui ./internal/app ./internal/usecase/session -run 'Test(TUI|SessionAPI|ChatAndResume|Resume|M6Alignment)' -count=1 -v -timeout=180s` — PASS, including production TUI PTYs, CLI recovery, and shared-session regressions; no race report. [Log](evidence/04-race.log).
- `go test ./... -count=1 -timeout=240s` — PASS across all packages, including architecture guards and toolkit PTYs. CLI package 178.808s. [Log](evidence/04-full-regression.log).
- `git diff --check` — PASS.

## Limits / handoff

No ticket-local blockers. Resume is explicitly by ID from the original workspace, not workspace discovery or a session browser (ticket 06). Historical conversation is restored for the next model instruction and readable by CLI; this slice does not add a bounded historical-transcript view. Provider/account management screens and workflow gate resolution remain separate tickets. The missing-result fixture is a deliberately truncated valid durable prefix after an actual approved effect, not a forced crash inside the filesystem publication syscall.

These are test-executable deterministic results, not a pinned release-binary acceptance run, live M9 signoff, or pilot authorization. No milestone/ATS scope was changed.
