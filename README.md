# Thrasymedes

An open-source, MIT-licensed coding agent for your terminal, written in Go. `thras` helps you explore a codebase, review proposed edits, fix bugs and resume work across sessions. It is built for macOS developers, with TypeScript/JavaScript project support.

Use a full-screen TUI or a line-oriented CLI. Both share the same agent loop, provider routing, file-access rules, approvals and durable session history—not separate permission models.

**Alpha:** `v0.1.0-alpha.4` targets macOS on Apple Silicon (arm64). Start in a trusted, disposable workspace. M9 live TUI acceptance has **not been demonstrated**: the remaining acceptance tickets were administratively closed by a maintainer-requested waiver/deferred live gate, not passing tests. This release exception does not open the developer pilot. [Acceptance disposition](docs/milestones/0011-full-screen-tui.md).

## What you can do

- Chat with streaming progress, inspect changes before approving them, and stop active work.
- Read workspace files, make scoped edits, inspect attributable diffs and restore matching checkpoints.
- Resume a saved session without automatically replaying tools or inheriting auto-write consent.
- Use ChatGPT sign-in, an OpenAI API key, or a configured OpenAI-compatible Chat Completions endpoint.
- Inspect context and tool traces; use optional skills, memory, managed worktrees, serial ticket workflows and lightweight delegation.
- Review separate commit and push proposals. Pull requests are a read-only handoff for manual creation, not automatically opened.

## Install

### macOS arm64 release

Requires macOS on Apple Silicon, `tar`, and [GitHub CLI](https://cli.github.com/) for this download example. No Homebrew formula or installer script is provided.

```sh
mkdir -p thras-download && cd thras-download
gh release download v0.1.0-alpha.4 \
  --repo ltphat2204/thrasymedes-coding-agent \
  --pattern 'thras_v0.1.0-alpha.4_darwin_arm64.tar.gz' \
  --pattern 'checksums.txt'
shasum -a 256 -c checksums.txt &&
  tar -xzf thras_v0.1.0-alpha.4_darwin_arm64.tar.gz &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 thras "$HOME/.local/bin/thras"
export PATH="$HOME/.local/bin:$PATH"
thras --help
```

Only extract/install if checksum verification succeeds. Add the `PATH` export to your shell profile to keep it across terminals. The checksum verifies downloaded bytes against the release manifest; it is not an independent code signature or a live acceptance result.

The alpha binary is not Developer ID signed or notarized. If macOS blocks a downloaded copy, review and allow only this trusted executable in **System Settings → Privacy & Security**, or build from source. Do not disable Gatekeeper globally.

### From source

Requires Git, **Go 1.25 or newer**, and the macOS compiler toolchain (Xcode Command Line Tools) for cgo/Code Mode. Source access is required; this module uses a local module path, so install from a checkout rather than `go install github.com/...@latest`.

```sh
git clone https://github.com/ltphat2204/thrasymedes-coding-agent.git
cd thrasymedes-coding-agent
git checkout v0.1.0-alpha.4 # requires the release tag
go install ./cmd/thras
export PATH="$(go env GOPATH)/bin:$PATH"
thras --help
```

## Connect a provider

**Version note:** `v0.1.0-alpha.4` fixes signed-in ChatGPT model selection in setup and `/provider`: entering ChatGPT model selection automatically loads an account-scoped catalog with a visible ↑/↓/Enter picker, loading state, and Retry/Back on empty/error results. Opening `/provider` or highlighting a route alone does not fetch a catalog. API-key/custom model entry is unchanged. Catalog listing contacts the provider but does not run inference or prove tool compatibility. Cancellation and stale results do not change the current session. The keyboard route menu and local-connection setup shortcuts remain available. In `v0.1.0-alpha.1`, use the explicit `thras tui --provider … --model …` commands instead.

Run `thras` with no arguments (or `thras tui`) from your workspace. A locally usable saved route opens a fresh session. If there is no saved default, **Connection setup** goes straight to model selection when it finds a usable remembered ChatGPT account, configured OpenAI API access, or one usable trusted custom endpoint, in that order. Press Esc at model selection to change the route. If there is no clear connection or the saved default no longer works, use ↑/↓ and Enter in the route menu; a broken default is not silently replaced. **Complete setup** saves your choice before opening chat; leaving setup early does not save a default.

Inference requires network access to the chosen provider and a model supporting the required streaming/tool protocol. Thrasymedes does not include a model or a free inference service.

### ChatGPT sign-in

An eligible ChatGPT account/workspace and provider preview access are required; availability is controlled by OpenAI. This route does not need `OPENAI_API_KEY` and does not fall back to API billing.

```sh
thras accounts login openai
thras models list --provider chatgpt
# Replace MODEL_ID with a model slug from the catalog:
thras tui --provider chatgpt --model MODEL_ID
```

If you have not signed in, select **ChatGPT — sign in with browser** in the route menu and press Enter to open your browser. Successful sign-in is remembered privately even if you leave setup; it does not itself pick a model or change a default. Model listing contacts the provider but does not prove tool compatibility; an optional `thras models probe --provider chatgpt --model MODEL_ID` makes a synthetic tool-call request and consumes capacity. Check your plan and purchased-credit settings at [ChatGPT Usage](https://chatgpt.com/settings/usage). Use `thras accounts logout openai` to disconnect locally; if remote revocation is unconfirmed, disconnect the app in ChatGPT settings too.

### OpenAI API key

Set your own key in your shell, not in a prompt or committed file. API usage is billed separately from a ChatGPT subscription.

```sh
export OPENAI_API_KEY='YOUR_API_KEY'
thras tui --provider openai --model gpt-4.1-mini
```

For a custom endpoint, first configure a trusted endpoint and account, then export its referenced environment variable. Neither API nor custom setup accepts secret text. See the [CLI reference](docs/cli-reference.md#custom-chat-completions-endpoints) for configuration and storage details.

Startup checks only local prerequisites, not remote authentication, model access or tool compatibility. If setup reports a config conflict, reload/reselect rather than overwriting the other change. If saving succeeds but opening fails, the default remains saved. After a provider rejection, inspect the failure and explicitly repair the account or choose another route before submitting a fresh instruction; startup never probes, falls back or retries your prompt for you.

## Use it

Run from the workspace you want the agent to inspect or edit:

```sh
thras                                 # full-screen startup; requires TTYs
thras tui                             # explicit full-screen entry; stdin/stdout must be TTYs
thras chat                             # line-oriented conversation
thras run 'Explain the parser and suggest a fix'
thras run --output jsonl 'Review this code'   # structured events on stdout
thras resume SESSION_ID                # CLI; waits for a fresh instruction
thras tui --resume SESSION_ID          # TUI; no turn starts on reopen
```

Use `thras tui --provider … --model …` (or `--endpoint … --model …` for custom routes) for a one-invocation choice. In `/provider`, **Save as default** affects future fresh sessions, including ordinary CLI invocations without overrides; **Open new session** uses the selected route without saving it. Neither action repins the existing session or grants editing, command or Git authority. Without a TTY, use `thras chat` or `thras run --output jsonl` rather than bare `thras`.

Resume explicitly by ID from the original workspace with the original account/credential and project-check configuration; omit provider/model overrides to reuse its pinned route even after defaults change. Restore access to the original route if unavailable. Unknown outcomes require inspection, not automatic retries.

### TUI controls

| Key | Action |
|---|---|
| Enter | Submit composer input while idle; never approves an action |
| Page Up / Page Down, Home / End | Navigate the transcript |
| Ctrl-R | Focus the pending action's exact review; scroll to the end before approving |
| `y` / `n` | Approve / deny only the focused, matching review |
| Tab | Edit an optional local-only decision reason; not a model instruction |
| Esc | Leave review/secondary view and return to the transcript |
| Ctrl-S | Stop the active turn; wait for cleanup to finish |
| Ctrl-D / Ctrl-C | Cancel active work, wait for cleanup and exit |

Local slash commands are not model prompts:

- `/help`, `/sessions`: command help and bounded saved-session selection.
- `/provider`, `/login`, `/logout`: inspect/select a route for a new session and manage ChatGPT sign-in while idle.
- `/context`, `/trace [REFERENCE]`, `/agents`: context/skills/MCP details, tool evidence and child-session status.
- `/workflow [RUN_ID]`: workflow/ticket state and exact pending commit review. Push remains in the CLI.

Unknown slash commands are rejected locally. Selecting a saved session or a new provider route grants no new tool authority.

## Permissions and safety boundaries

**Per-edit approval is the default.** Line-oriented sessions show the exact edit and require terminal `yes`; the TUI uses focused review. `--non-interactive` cannot approve actions for you. To explicitly allow routine direct main-agent edits in a **fresh** session:

```sh
thras tui --auto-write
thras chat --auto-write
thras run --auto-write 'Fix the typo'
```

Auto-write retains workspace scope, stale-file checks, checkpoints and durable outcomes. It does **not** authorize nested Code Mode edits, child-session edits, restores, commands, commit or push. It is not saved or inherited on resume; combining it with resume is refused. Stop cancels work but does not undo completed effects.

**Git workspace restrictions:** in conventional Git checkouts and managed worktrees, model-requested project checks, LSP and MCP calls are disabled from task start because their Git effects cannot be confined. Approvals or MCP grants do not override this. File reads and approved edits still work; run tests independently outside the managed task. In plain directories, checks keep their own fresh approvals. The standalone developer `thras lsp --enable-lsp ...` command is a separate explicit operation.

This is **not a general shell agent or an OS sandbox**. Checks in plain directories and trusted LSP/MCP servers can execute with your user privileges and access files/network. Code Mode's macOS worker has narrower isolation, not a blanket guarantee for all operations. Use only trusted projects and servers. Separate commit/push gates never follow from edit consent. See the [detailed reference](docs/cli-reference.md#workspace-review-and-typescript-navigation) before enabling optional tools.

## Privacy, cost and alpha limitations

- Sessions, checkpoints and tool evidence are stored locally, outside the workspace. Conversation/tool logs may contain source code or secrets; protect them and review before sharing.
- Prompts, selected history and broker results—including file content—are sent to your configured provider. Local-first does not mean offline/private inference. Share only content you are authorized to disclose.
- ChatGPT tokens are stored in an owner-only local credential file; custom credentials reference environment variables. Use trusted user configuration, never a workspace file, to authorize endpoints.
- You are responsible for provider terms, account eligibility, billing and budgets. Probes, compaction, reviewers and delegated sessions can consume capacity too. Unknown usage/cost is not zero, and local rate-limit handling is not a spending cap.
- The alpha release targets macOS arm64. Other platforms, provider/model combinations and toolchains are not claimed validated. Code Mode depends on macOS cgo/Seatbelt verification and is withdrawn if verification fails.
- TUI lists/views are bounded, and a complete restored historical transcript is not available in the TUI. Inspect retained evidence through the CLI when needed. Cancellation cannot guarantee cleanup of detached jobs or reverse published effects.
- The retained offline candidate and scripted safety/rehearsal evidence are not a live TUI acceptance run. [M9-AC-01/02 remain unpassed](docs/spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui), deferred under the release exception; no pilot invitation is implied.

## Documentation and contributing

- [CLI/configuration reference](docs/cli-reference.md) — advanced commands, checks, workflows, context, tools and recovery.
- [Feature specifications](docs/spec/0001-go-coding-harness/README.md), [architecture](docs/spec/0001-go-coding-harness/sad.md), [decisions](docs/adr/) and [glossary](GLOSSARY.md).
- [Milestones and acceptance](docs/milestones/README.md), [evaluation fixtures](evals/), and [repository conventions](AGENTS.md).

Contributions are welcome. Read `AGENTS.md`, keep changes scoped, add deterministic regression coverage, and describe behavior and safety-boundary changes. Report reproducible bugs or propose a change through the repository's available collaboration channels; do not attach credentials or unredacted session logs.

From a Go 1.25+ checkout, with cached/downloadable modules:

```sh
go build ./cmd/thras
go test -vet=off ./...
go vet ./...
git diff --check
```

The deterministic suite uses fixture providers and does not require live credentials. Some platform/toolchain gates need explicit prerequisites. `go vet ./...` currently has known baseline diagnostics; run it separately rather than presenting it as a passing gate ([recorded limitations](.scratch/m9-full-screen-tui/review-fixes-evidence.md)). Live provider tests/evaluations require separate explicit authorization and a declared profile/budget; they are not implied by a test command or contribution.

## License

[MIT](LICENSE) © 2026 Lê Tấn Phát. Provider services and dependencies have their own terms and licenses.
