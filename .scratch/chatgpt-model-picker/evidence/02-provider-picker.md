# Ticket 02 — provider picker implementation evidence

Status: implemented and verified offline. Feature-wide MC acceptance, standalone-artifact catalog validation and milestone signoff remain pending ticket 03.

Implementation revision: `6f4bd5946666a04069851531fad4c91675f5bce3` on `feat/chatgpt-model-picker-02`.
Base: `daf2645499f5bd0776a26c94190f21e88e05f6a9` (ticket 01 merged into integration). The assigned `/tmp/thras-chatgpt-picker-02` worktree was clean and HEAD equaled that integration tip before changes. No reset was used. After the implementation commit, `git merge --no-edit feat/chatgpt-model-picker` returned `Already up to date`; integration still pointed at that base. All changes and generated artifacts were confined to the assigned worktree, except a Graphify command log in `/tmp`.

Platform: Darwin arm64; `go version go1.25.5 darwin/arm64`.

## Boundary and implementation

The user explicitly requested production PTY tests. These are actual subprocesses/real PTYs using the production executable entrypoint, dispatch, application, provider and persistence code, with deterministic loopback HTTP and fake browser adapters. They are **test-executable production-entrypoint evidence**, not installed/released standalone-binary catalog validation. No live credentials, real OpenAI call, external browser, inference or capability probe was used in the new picker tests.

- `/provider` stays local until ChatGPT is submitted as the route. Its intended registration comes from the active saved account, not the current session pin.
- Both surfaces now share `modelPicker`, its rendering/navigation/loading/retry behavior, the asynchronous discovery lifecycle and `Management.DiscoverChatGPT` policy delivered by ticket 01. Rendering and key handling do not initiate extra requests.
- Picker pointer identity binds outcomes to their generation. Back invalidates/cancels the picker and clears any reviewed pin/save closure. A delayed old outcome cannot overwrite a different route or newer screen. Exit cancels and joins discovery before restoring the terminal.
- Active registration is checked when accepting results, reviewing, and starting save/open; the existing use-case save/open paths retain their own account checks. Drift clears review/actions and returns to route selection without activating an account.
- Enter only reviews the highlighted listed ID. Existing F3 Save and F4 Open remain separate; save/open are excluded while cancelled discovery drains. API/custom manual entry and Escape behavior are retained.
- Small-terminal PTYs caught hidden empty/error feedback and off-screen reviewed actions. Shared picker status rows now keep feedback visible; provider review scrolls to its actions.

## Commands and results

All commands ran through `rtk proxy sh -c` from `/tmp/thras-chatgpt-picker-02`.

1. `graphify extract . --code-only --no-cluster`, then `graphify query "provider setup catalog picker" --budget 2200`: local AST-only navigation, no LLM/API call; findings verified against source. Generated graph is ignored.
2. Initial TDD red: `go test ./cmd/thras -run '^TestProviderChatGPTPickerReviewsNonFirstWithoutEffects$' -count=1` failed waiting for `First choice`; the real screen displayed `Model ID >`. The same test passed after implementing the picker entry/list/review slice.
3. Next observable red: `go test ./cmd/thras -run '^TestProviderChatGPTPickerLongList' -count=1` failed waiting for `Open new session` at 48×12; scrolling reviewed actions into view made it pass. An earlier test-input attempt combined `/provider` and route entry before focus changed; it was corrected to wait for the route screen and is not product-failure evidence.
4. Lifecycle PTYs failed when small-terminal empty feedback was below the viewport; targeting the feedback row in the shared picker made them pass. Drain PTYs failed on missing visible waiting feedback; provider actions now explain the drain exclusion, and exit dismisses the overlay to expose the wait status. Each slice was rerun green before the next change.
5. Updated legacy provider ChatGPT tests to serve deterministic catalogs and select listed models; retained no-network-on-view-opening, manual API/custom and fresh-approval assertions. During this update, a missing test-only `fmt` import caused a compile failure and was corrected. One legacy Escape regression exposed an overbroad Back change; Back was narrowed to ChatGPT, preserving API/custom Escape.
6. Final focused regressions after shared lifecycle/key-handling review cleanup: `go test ./cmd/thras -run '^TestProviderChatGPTPicker|^TestTUIProvider|^TestSetupChatGPTPicker|^TestStartupChatGPT' -count=1`: passed in 10.794 seconds.
7. Final `go test ./... -count=1`: passed; `cmd/thras` took 239.344 seconds. [Full suite log](02-full-suite.log).
8. Final `go test -race ./cmd/thras -run '^TestProviderChatGPTPicker|^TestTUIProvider|^TestSetupChatGPTPicker|^TestStartupChatGPT' -count=1`: passed in 163.392 seconds. Darwin linker emitted an `LC_DYSYMTAB` warning; no race report or test failure. [Focused race log](02-race.log).
9. `go test -c -o .scratch/chatgpt-model-picker/evidence/02-thras.test ./cmd/thras`, followed by `/tmp/thras-chatgpt-picker-02/.scratch/chatgpt-model-picker/evidence/02-thras.test -test.run='^TestProviderChatGPTPicker|^TestTUIProvider|^TestSetupChatGPTPicker|^TestStartupChatGPT' -test.count=3`: passed. [Repeated executable PTY log](02-pty-repeat.log). Test-executable SHA-256: `982b0b4de93b043647b041cc9355c44eb05a567a08313646857b3072860cd13c`. Binary was not committed and was removed after verification.
10. `git diff --check`: passed before implementation commit.

The final verification runs preceded the implementation commit and cover its exact code/test contents. Documentation/evidence publication follows separately.

## Observable coverage

New `cmd/thras/tui_provider_picker*_test.go` PTYs cover:

- View-only zero requests; selecting ChatGPT automatically fetches exactly once, with intended bearer/endpoint provenance. A session pinned to registration A discovers and opens registration B after B is explicitly activated; the original journal stays byte-for-byte unchanged.
- Visible IDs/names, filtered hidden rows, non-first review with no session/default effects, forty-row scrolling, resize to 48×12 and exact reviewed/default/new-pin IDs.
- Loading with repeated Enter/F3/F4/navigation/resize suppression, controlled delayed body, Back to route entry, switching to manual API selection, and rejection of late old results.
- Empty then error then explicit Retry; one request per attempt, no cached/pinned/manual ChatGPT fallback, safely summarized raw error canary.
- Real account-store drift while receiving the catalog, before review, before Save and before Open. Invalidated action keys cannot resurrect review. No new default/session/journal effects.
- Independent save/open effects: saving model-35 keeps the original session/pin; opening model-01 does not change that saved config. Existing action tests additionally verify restart/default, resume, failed save and fresh approval behavior.
- Cancellation plus real PTY termios restoration. A deterministic transport drain barrier proves exit cannot restore early and Back → API review → Open cannot bypass outstanding discovery work.
- Access-token canaries in labels absent from terminal output, defaults and selected journal; hidden records and raw failure canaries do not leak. Existing shared adapter tests and setup regressions retain broader sanitization/cancellation/account coverage.

Independent checks inspect config bytes, session inventory, exact journal headers, original journal bytes, registration IDs and HTTP counters. Unexpected provider paths fail fixtures, distinguishing discovery from forbidden inference/probe. Existing full-suite inference fixtures are deterministic offline regressions, not live inference.

## Limits and non-claims

- No standalone release/installed-binary catalog validation was attempted for ticket 02. The new tests replace outbound adapters in a compiled test executable running production code. Existing standalone startup/API regression PTYs pass in the full suite; they do not convert this catalog evidence into standalone validation.
- No live credentials/services, Linux run, whole-suite race run, release publication, fresh external review, feature-wide MC acceptance, pilot, live gate or milestone signoff is claimed. Ticket 03 remains responsible for integration verification and acceptance assessment.
