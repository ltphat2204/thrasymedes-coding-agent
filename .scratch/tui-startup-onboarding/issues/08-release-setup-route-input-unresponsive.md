# Connection setup Route input appears unresponsive in release alpha.2

Status: implemented and verified offline; release not published
Type: bug
Reported: 2026-12-04
Version: v0.1.0-alpha.2 (GitHub release binary)
Platform: macOS arm64

## Report

The user cannot type at the `Route >` prompt in Connection setup and cannot reach ChatGPT login. This blocks first-run onboarding.

The screenshot shows `No saved default model route; choose a route to set up`, an empty `Route >` prompt, `Composer disabled`, and the instruction `Draft input is not echoed`.

After being advised to enter `chatgpt` and press Enter, the user replied: “không gõ được, ghi nhận lỗi” (cannot type; record the bug).

## Steps reported

1. Install the macOS arm64 v0.1.0-alpha.2 release binary.
2. Run `thras` and reach Connection setup with no saved default route.
3. Try typing into `Route >` to select ChatGPT.

Expected: Route selection accepts keyboard input with understandable feedback and permits proceeding to ChatGPT login.
Actual: User reports being unable to type; login is inaccessible through this screen.

## Evidence and uncertainty

- User-provided screenshot: `Screenshot 2026-12-04 at 05.20.10.png` in this Codex conversation.
- Installed release archive passed SHA-256 verification; installed binary matched the extracted release binary and `thras --help` succeeded.
- Reproduced the blank prompt with the installed arm64 release binary in an isolated macOS PTY. Before Enter, no draft appeared; after Enter, the same `chatgpt` keystrokes produced `Draft route: chatgpt` and `F2: Login`. The tested release accepts the keys but hides the draft by design; this does not establish what happened in the reporter's terminal after Enter.
- The reporter's terminal application/version and result after Enter are not recorded.

## Approved behavior and acceptance criteria

- Keep explicit invocation and usable saved-route precedence unchanged. A broken saved default opens the route menu and must not silently select another provider.
- Without a saved default, prefer the remembered locally usable active ChatGPT account, then OpenAI API with its configured key available, then exactly one locally usable trusted custom endpoint. Enter model selection directly for that suggestion without route/account prompts; Esc returns to the route menu.
- When no route is locally ready, multiple custom endpoints are usable without a higher preference, or a saved default is broken, show an Up/Down menu with visible selection, Enter activation, and entries for ChatGPT, OpenAI API and each configured trusted custom endpoint. The menu replaces reliance on typing an unechoed route name; the original keybinding root cause remains unconfirmed.
- If there is no remembered usable ChatGPT connection, label the entry as browser sign-in. Only Enter on that entry launches the reused login flow. Initial sign-in establishes the first active ChatGPT account, and success advances directly to model selection without another route/account confirmation.
- Selecting a model does not save the default. Explicit Complete setup saves the endpoint/account/model before opening a session. Login alone does not save a default, and subsequent sign-ins do not rewrite the saved route or change a session pin. No remote probe, unsolicited browser launch or automatic fallback.
- Verify startup, menu navigation and sign-in transitions through the production PTY seam with fake account/browser adapters. Check stores, session inventory and request counters independently.

## Offline fix evidence

- `go test ./cmd/thras -run '^(TestTUIStartup|TestStartup)' -count=1 -timeout=100s` passed (37 tests) on macOS arm64. Production PTYs cover API-key direct-to-model setup and precedence over custom, the visual menu and arrow/Enter input, an unusable saved route, custom endpoint ambiguity, and exact default reuse after restart. Scripted ChatGPT adapters cover browser activation only on Enter, cancellation/drain, direct advancement to model, and reuse of a remembered account over the API route.
- `go test ./... -count=1 -timeout=300s` passed (722 tests in 39 packages). `go vet ./...` reports eight unkeyed struct literals in unchanged infrastructure files.
- This verifies the working-tree fix, not a published release, real provider login, inference, or milestone-level acceptance.

Traceability: [ADR 0025](../../../docs/adr/0025-separate-tui-setup-defaults-from-session-authority.md) · [FSD §7.4](../../../docs/spec/0001-go-coding-harness/fsd.md#74-tui-startup-and-saved-default-routes) · [ATS M9.1](../../../docs/spec/0001-go-coding-harness/ats.md#m91--tui-startup-and-saved-default-routes) · [M9.1 milestone](../../../docs/milestones/0013-tui-startup-and-saved-default-routes.md).

## Comments

- 2026-12-04: Recorded at the user’s request; no code fix or live provider request performed.

- 2026-12-04, reporter follow-up: Login succeeded, but reopening `thras` still leaves the user unable to type at `Route >`. Authentication therefore did not resolve the onboarding blocker. Reporter identifies keybinding/input handling as the suspected problem.
- Additional screenshot: `Screenshot 2026-12-04 at 05.21.38.png` in this Codex conversation. It again shows Connection setup, no saved default model route, an empty Route prompt, and Composer disabled.
- Investigation focus: startup setup keyboard event routing, focus, and draft rendering. Successful login does not itself save a default route; the missing default message alone is not evidence of an authentication failure. Keybinding root cause remains unverified until source inspection or reproduction.

- 2026-12-04, CLI bypass verification by agent on installed release: `thras accounts list openai` reported an active account; `thras models list --provider chatgpt` included `gpt-6-luna`.
- Running `thras tui --provider chatgpt --model gpt-6-luna` inside a PTY opened a fresh session directly, showing the ChatGPT route, model `gpt-6-luna`, and an idle composer. Typing `test-input` visibly updated the composer. Exited with Ctrl-D without submitting a prompt or making an inference request.
- Workaround: run `thras tui --provider chatgpt --model gpt-6-luna`. This invocation does not save a default route.
- These results narrow the reported failure to Connection setup Route input/feedback rather than all TUI text input. They do not establish a specific keybinding root cause or verify model inference. No source fix was performed during that investigation.
