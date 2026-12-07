# Ticket 01 — setup picker implementation evidence

Status: implemented and verified offline; feature-wide MC acceptance and milestone signoff remain pending.

Source revision: `3430e801d28ea1fa9290847cabfd11677e744705` on `feat/chatgpt-model-picker-01`.
Base/integration tip checked before implementation: `7b399b4ac368dfd23ff77bb4eeea70e4ece64679`. The assigned worktree was clean and HEAD equaled the integration tip. No reset was used. `git merge --no-edit feat/chatgpt-model-picker` returned `Already up to date` after the implementation commit.

Platform: Darwin arm64; `go version go1.25.5 darwin/arm64`.

## Test boundary and implementation

The user's request explicitly included production PTY tests. Tests use the existing production-entrypoint executable seam: actual subprocesses and real PTYs, production command dispatch/application/provider/storage code, fake browser and deterministic loopback HTTP adapters. No real account credentials, browser launch, OpenAI request, inference or capability probe was authorized or performed.

- `Management.DiscoverChatGPT` is the shared account-scoped discovery policy for ticket 02 to reuse. It checks the intended registration before and after discovery; the concrete adapter also compares identity under the existing credential lock before renewal/dispatch. CLI catalog behavior still uses the existing unbound explicit listing path.
- `modelPicker` holds only live provisional list data, account identity, cursor, loading/error state and cancellation. Its pointer identifies a picker generation. Back and successful sign-in invalidate that generation. Old outcomes are consumed without replacing a newer draft.
- Setup starts discovery only after entering ChatGPT model selection, including local suggestion or successful explicit login. API/custom manual entry and saved/explicit route startup remain outside this boundary.
- Completed discovery workers are explicitly joined before permitting terminal exit or setup completion. Cancelled discovery still draining after Back cannot be bypassed by completing an API setup draft.
- Existing shared route review/default publication/session opening capabilities remain responsible for their effects. Completion rechecks identity and stays explicit.

## Commands and results

Commands below were run through `rtk proxy sh -c` with working directory `/tmp/thras-chatgpt-picker-01`.

1. `graphify extract . --code-only --no-cluster`, then `graphify query "startup setup catalog" --budget 2000`: built a local AST-only navigation graph (no LLM/API calls); verified findings against current source. Generated graph is ignored.
2. Initial TDD red: `go test ./cmd/thras -run '^TestSetupChatGPTPickerReviewsHighlightedModel$' -count=1` failed waiting for `First choice`; the PTY still displayed `Model ID >`. After implementing the discovery/list/review slice, the same test passed.
3. `go test ./cmd/thras -run '^TestSetupChatGPTPicker|^TestStartupChatGPT' -count=1`: passed, including the final non-first saved/pinned route checks (also included in subsequent full/race runs).
4. `go test ./internal/presentation/... ./internal/usecase/provider/... ./internal/infrastructure/provider/... ./internal/usecase/session/... -count=1`: passed.
5. Final `go test ./... -count=1`: passed, including `cmd/thras` in 229.353 seconds. [Full suite log](01-full-suite.log).
6. Final `go test -race ./cmd/thras -run '^TestSetupChatGPTPicker|^TestStartupChatGPT|^TestChatGPTModel' -count=1`: passed in 65.347 seconds. Darwin linker emitted an `LC_DYSYMTAB` warning; no race report or test failure. [Race log](01-race.log).
7. `go test -c -o .scratch/chatgpt-model-picker/evidence/01-thras.test ./cmd/thras`, followed by the **absolute executable path** with `-test.run='^TestSetupChatGPTPicker|^TestStartupChatGPT' -test.count=3`: passed. [Repeated executable PTY run](01-pty-repeat.log). SHA-256 of that test executable: `8be5121cade3644cf45191cf1e4fcda78124056fcd51958f5cba7c78a0e406bc`. The local binary is not committed. An initial invocation using a relative path failed because child fixtures change working directory; rerunning via the absolute path resolved that harness invocation error.
8. `git diff --check`: passed before the implementation commit.

## Observable evidence

New tests in `cmd/thras/tui_setup_picker{,_lifecycle,_drain}_test.go` cover:

- Bare startup and explicit TUI setup after fake explicit login and remembered-account suggestion; navigation alone has no catalog effect.
- Visible IDs/names, hidden-record exclusion, non-first review, exact non-first default and session pin, and no default/session/worktree/writer effects before Complete setup.
- Loading and repeated Enter suppression; request counters unchanged by resize/navigation; explicit empty/error Retry with one fresh request each; Back and subsequent fresh discovery after a delayed old request.
- Forty-row navigation beyond the viewport and resize down to 48×12; highlighted model review remains usable.
- Actual account-store switching during delayed response-body consumption, before model review and before Complete setup. Original bearer provenance is checked independently; drift does not publish a default or create a session.
- Exit cancellation/restored termios and a deterministic transport-drain barrier proving the process cannot restore/exit early. Back → API draft → Complete setup also cannot bypass that barrier.
- Credential canaries in catalog display names, safe failure summaries (raw error canary absent), and no manual ChatGPT input. Unexpected provider endpoints fail fixture assertions, distinguishing discovery from inference/probing.

Updated remembered-ChatGPT tests now serve a live deterministic catalog instead of typing hidden Model IDs, and retain zero-request assertions after saved-default startup. Existing standalone production startup PTYs, API/custom routes, preserving/trusted save errors, resume/approval/lease tests run in the passing full suite.

## Limits and non-claims

- The new catalog PTYs run a test executable calling the production entrypoint with outbound adapters replaced. They are not installed/released standalone-binary catalog validation. A separate standalone-binary TLS-proxy fixture was attempted, failed before discovery on this macOS environment, and was removed; it is not passing evidence. Existing standalone production startup regressions do pass in the full suite.
- No live credentials/endpoints, external browser, network inference, release build publication, Linux execution, or whole-suite race run was performed. The race run is explicitly focused.
- Ticket 02 (`/provider`) is not implemented. Its behavior and feature-wide MC-01–MC-07 acceptance remain pending. No milestone, pilot, live gate or release acceptance is claimed.
