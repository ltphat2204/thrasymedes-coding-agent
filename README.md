# Thrasymedes

Thrasymedes is a local-first coding agent written in Go for macOS developers working in TypeScript and JavaScript repositories. The `thras` CLI reads workspace files, proposes edits, requests a developer-configured check, and resumes sessions without replaying actions.

## Status

The M0 CLI is implemented and [verified with a scripted provider](evals/bug-04/m0-evidence.md). The [live BUG-04 trial](evals/bug-04/live-m0.md) is still required to pass M0. [M1](docs/milestones/0002-provider-management.md) adds provider management. The first slice (ChatGPT sign-in, live model listing and new sessions) is verified offline; live preview and BUG-04 acceptance are still open.

## System overview

- The Go agent loop streams OpenAI Responses and records private session events for inspection and resume.
- The Tool Broker scopes file access and requires explicit approval for edits and project checks. Future Code Mode calls will use the same broker.
- Routine edits will use checkpoints in the current workspace. Managed Git worktrees will isolate tasks that need separation. Commit, push, and pull request actions will each require explicit approval.
- The coding core will add context compaction, TypeScript language intelligence, project skills and memory, and bounded coding delegation. A full-screen TUI will follow core stabilization and share the CLI's session and approval rules.

Model requests will go to the configured provider. Workspace and session operations are designed to run locally.

## Repository layout

| Path | Purpose |
|---|---|
| [`cmd/thras/`](cmd/thras/) | Go entry point for the `thras` executable |
| [`docs/spec/0001-go-coding-harness/`](docs/spec/0001-go-coding-harness/README.md) | Feature index, use cases, and RFC, PRD, SRS, SAD, FSD, and ATS |
| [`docs/adr/`](docs/adr/) | Accepted architecture decisions |
| [`docs/milestones/`](docs/milestones/README.md) | Delivery milestones and acceptance criteria |
| [`evals/`](evals/) | Benchmark catalog, pinned BUG-04 fixture, and acceptance evidence |
| [`AGENTS.md`](AGENTS.md) | Repository conventions and pointers to agent configuration |

Runtime packages live under [`internal/`](internal/). The [SAD](docs/spec/0001-go-coding-harness/sad.md) describes the intended package boundaries. The [ATS](docs/spec/0001-go-coding-harness/ats.md) defines acceptance scenarios and the internal benchmark and developer pilot.

## Run the CLI

Requires Go 1.25 or newer. Run `go install ./cmd/thras` from this checkout and put the Go bin directory on `PATH` (`$(go env GOPATH)/bin` by default). Then, from a trusted disposable workspace with `OPENAI_API_KEY` set:

```sh
thras run --output jsonl 'Review and fix the bug'
thras chat
thras resume SESSION_ID
```

### ChatGPT plan preview

Use a separate, explicit route for new sessions without an OpenAI API key:

```sh
thras accounts login openai
thras models list --provider chatgpt
thras run --provider chatgpt --model MODEL_ID 'Explain this code'
thras chat --provider chatgpt --model MODEL_ID
```

Choose a listable slug from the first column. Listing fetches the current catalog but does not establish tool compatibility. `thras models probe --provider chatgpt --model MODEL_ID` explicitly requests one synthetic tool call without executing it; this uses plan capacity. You can also configure a named or default `chatgpt-plan:active` route as in the [configuration example](docs/spec/0001-go-coding-harness/fsd.md#15-configuration). It always uses the active account and fixed OpenAI origin. This route requires an eligible account/workspace and OpenAI preview access. Review plan and purchased-credit settings at [ChatGPT Settings → Usage](https://chatgpt.com/settings/usage); Thrasymedes does not control those settings or fall back to the API-key route. Access is renewed on the same registration when needed. `thras resume SESSION_ID` uses the saved ChatGPT account, endpoint, and model without consulting the catalog or requiring provider/model flags.

Use `thras accounts logout openai` to clear local tokens and attempt remote revocation. If the CLI cannot confirm revocation, disconnect the app in ChatGPT Settings. `thras accounts login openai` reconnects the most recent registration. After signing out, use `thras accounts login openai --new` to register a different account or `thras accounts login openai --account ACCOUNT_ID` to reconnect a saved registration using the ID shown at sign-in. A session cannot be reopened under a different account.

**Sign-in and privacy.** The browser flow sends you to OpenAI for sign-in and consent. Thrasymedes keeps your verified account identifier, registration, and tokens in an owner-only local credential file under `thras/` in `XDG_CONFIG_HOME` (when absolute) or your platform's user configuration directory. The store must be outside the workspace. The account token goes to OpenAI for catalog and inference; the inference request includes your instructions, relevant conversation history, and broker results, which may contain workspace content. Private local session logs retain conversation and tool events, but not login tokens. Only run model requests with workspace content you are allowed to share. See [OpenAI’s privacy policy](https://openai.com/policies/privacy-policy/) and [ChatGPT sign-in terms](https://openai.com/policies/sign-in-with-chatgpt-terms/).

### Custom Chat Completions endpoints

Configure trusted endpoints in `~/.config/thras/config.yaml`. The file and its containing user directories must be owned by the current user and not writable by group or others; an in-workspace file cannot authorize a destination. Use HTTPS for remote endpoints or numeric loopback HTTP for local endpoints. Set each referenced environment variable to that endpoint's credential; do not put values in YAML or reuse references or key values across distinct custom origins.

```yaml
schema: thras.config/v1
# Optional: model: {default_route: balanced}
providers:
  lab-a: {kind: openai-chat-completions, base_url: http://127.0.0.1:8000/v1}
  lab-b: {kind: openai-chat-completions, base_url: http://127.0.0.1:8001/v1}
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
  gateway-b: {endpoint: lab-b, credential: 'env:LAB_B_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
  custom-b: {account: gateway-b, model: vendor/coding-model}
  balanced: {round_robin: [custom-a, custom-b], authorized: true}
```

Replace the example model IDs with models that support Chat Completions streaming and the tools you intend to use. `thras models list --endpoint lab-a` fetches that endpoint's catalog, not its tool capabilities. `thras models probe --endpoint lab-a --model vendor/coding-model` makes one opt-in inference request to verify a synthetic tool call without executing it or advancing a pool. A successful probe is evidence for that endpoint and model, not a guarantee for other tools or models. Use `thras run --model custom-a 'Explain this code'` for a direct route, or `thras run --model balanced 'Explain this code'` to assign a new session from the pool. `chat --model balanced` also assigns once at session start; the CLI shows its concrete route.

Set `authorized: true` **only** if every endpoint operator authorizes this load balancing and it respects applicable provider terms and shared limits. Do not use a pool for ChatGPT subscriptions, proxies that rotate them, or to bypass provider limits. Use distinct API bases and credentials. Disabled or incompatible members are skipped; a pool with no eligible members fails rather than falling back. To declare incompatibility, set `tool_support: unsupported` on a provider (all its models) or on a member route (its selected model). `supported` and omission preserve eligibility but are not capability evidence; allocation never probes or consults the catalog.

Assignment is shared by invocations using the same private state directory. Listing, probes, direct routes and resume do not advance the pool. Resume uses the saved account, endpoint name and API base, and model ID, even if the aliases or default have changed. If that account or trusted endpoint is missing, disabled, or retargeted, restore the original configuration or start a new session.

If custom accounts share a provider limit, give them the same non-secret `quota_scope` in their account entries. Without one, the scope is the endpoint origin and configured account; the ChatGPT plan uses one app-wide scope. HTTP 429 and recognized inference-stream limits record a local observation, not a remaining-quota estimate. The CLI persists the cooldown across invocations using the same private local state. `Retry-After` accepts seconds or an HTTP date, capped at five minutes of local cooldown, with a one-second default and at most five seconds of inline waiting. A cooling pool assignment fails without advancing or selecting another member; direct inference and probes cannot bypass a shared cooldown either. This is not a distributed quota tracker.

An API-key invocation with no explicit model and no identifiable configured default can still start if the ambient YAML is malformed. Use `--provider openai` to explicitly ignore user route configuration. A selected named or configured default route never falls back on setup, authorization, or inference failure.

Run `go test ./...` from the Thrasymedes checkout to verify the CLI without live credentials.

`run` sends one instruction. `chat` starts a session and sends one turn per non-empty stdin line; EOF exits. `resume SESSION_ID` opens an existing session and waits for a new line before calling the model. Without an ID, `resume` selects the most recently written session in your state directory. Run it from the original workspace with the same `THRAS_PROJECT_CHECK` argv (or leave it unset if originally disabled). Omit `--provider` and `--model` to reuse the session’s pinned route. OpenAI API-key sessions require the original `OPENAI_API_KEY`; the header stores only an opaque fingerprint of that key. ChatGPT plan sessions require the original signed-in registration, not the original token. Both line commands stop on a failed, cancelled, or approval-blocked turn. They write prompts and the session ID to stderr. With `--output jsonl`, stdout streams task events; `--output json` returns an array of results for `chat` and `resume`, and one result for `run`. If `chat` or `resume` reaches EOF without a non-empty instruction, JSONL prints a `session.idle` status with the real session ID and JSON returns it as the sole array entry. No turn is created and no model is called. Structured setup and log failures are `cli.error` records with a `phase`, separate from task events.

All three commands can read files and propose replacements of existing regular UTF-8 files. An edit shows the workspace, target and complete quoted before/after contents on stderr. Type `yes` and press Enter to approve just that proposal. Stdin and stderr must refer to the same terminal; stdout can be redirected independently. JSONL approval events identify the request, tool and decision without the rendered review or prompt. `--non-interactive` or unavailable approval records the blocked request and exits **3** (`approval_required`). Denied or stale edits leave the file unchanged and return a refusal to the model. Cancellation exits **130** and does not undo published changes.

To let the agent request **one project check**, set `THRAS_PROJECT_CHECK` from your shell to a JSON array containing an absolute executable path followed by its fixed arguments. For example, adjust the Node path for your installation:

```sh
THRAS_PROJECT_CHECK='["/opt/homebrew/bin/node","--test"]' thras run --output jsonl 'Fix the bug and request the project check'
```

Leave the variable unset to disable the check. The model cannot supply command arguments, an environment, or a working directory. Every request requires fresh approval of the quoted argv and workspace. The check runs directly in that workspace without a shell wrapper, with an empty environment and stdin from `/dev/null`. If the check needs to find another executable, account for the lack of an inherited `PATH` or other environment variables.

**Approve only in a trusted, disposable workspace.** The check runs with your privileges and is not OS-sandboxed. Approval covers the invocation, not a snapshot of the executable or project code. An empty environment does not prevent that code from accessing your files or the network.

The session records each approval and observed check result, including the exit code or signal when available, and up to 8 KiB of combined stdout and stderr with truncation indicated. Text prints the result and quoted output; JSONL streams the structured tool result; JSON returns the task summary and session ID. A failed check or failure to start is a tool result, not necessarily a failed turn. The check has a 10-second timeout and a one-second output-drain limit. Cancellation or timeout signals the active process group, including while output is still draining after the launcher exits. It does not undo effects, or guarantee cleanup of detached jobs or jobs left behind after normal exit.

Sessions are private JSONL logs under `${XDG_STATE_HOME:-$HOME/.local/state}/thras/sessions/`, outside the workspace. The log restores conversation and recorded tool results as context, not as work to execute. If a durable tool start has no result, `resume` reports an unknown outcome: inspect the workspace before giving a fresh instruction. No action or approval is replayed. A busy session or a log with an unterminated final record is refused without appending. Older logs without a session header or (for the OpenAI API-key route) a credential fingerprint cannot be resumed.

The broker supports plain trees and conventional Git checkouts, not gitfiles, linked worktrees or bare repositories. It rejects links and Git metadata. Edit publication uses an atomic replacement that retains basic permission bits, not inode identity, ACLs or extended attributes. Keep the workspace in place; the stale-file checks detect changes made while reviewing, but replacement is not compare-and-swap against a concurrent writer. This is not an OS sandbox.
