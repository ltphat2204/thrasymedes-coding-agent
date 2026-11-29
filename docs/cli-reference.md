# Thrasymedes CLI reference

**Version:** 0.1 · **Status:** Source reference with post-alpha M9.1 startup guidance. The `v0.1.0-alpha.1` release does not include M9.1; use explicit `thras tui` and configure the provider before launching that tag.

Moved from the former repository README; historical milestone-progress claims have been removed or superseded. See the [README](../README.md) for installation and a quick start. Commands below describe implemented interfaces, not a claim that every live provider/platform combination has passed acceptance.

The Go CLI and full-screen TUI share session lifecycle, provider routing and Tool Broker policy. Per-edit approval is the default; auto-write is a fresh-invocation opt-in for direct main-agent edits only. Checkpoints, optional managed worktrees, context compaction, TypeScript navigation, planning/ticket workflows, reviewed commit/push proposals and a read-only PR handoff are implemented. The CLI does not create PRs.

**Release exception:** M9 tickets 11/12 are administratively resolved by a maintainer-requested waiver/deferred live gate. M9 live acceptance has **not** been demonstrated; neither M9-AC-01 nor M9-AC-02 is marked passed. This does not authorize a live attempt or open the developer pilot. See the [milestone](milestones/0011-full-screen-tui.md) and [ATS](spec/0001-go-coding-harness/ats.md#m9--required-full-screen-tui).

Model requests go to the configured provider; local-first does not mean offline inference or an OS sandbox.

## Run the CLI

Requires Go 1.25 or newer. Run `go install ./cmd/thras` from this checkout and put the Go bin directory on `PATH` (`$(go env GOPATH)/bin` by default). Then, from a trusted disposable workspace with `OPENAI_API_KEY` set:

```sh
thras run --output jsonl 'Review and fix the bug'
thras chat
thras resume SESSION_ID
```

### Full-screen TUI — streaming, exact review, Stop, resume and local commands

On an M9.1 source build, zero-argument `thras` and explicit `thras tui` both open the full-screen TUI. Both require a TTY on stdin and stdout; use `thras chat` or `thras run --output jsonl` without a TTY. Use `thras tui` when supplying TUI flags; root help and explicit subcommands are unchanged. For example, from a trusted disposable workspace:

```sh
thras
thras tui --provider openai --model gpt-4.1-mini --workflow direct
thras tui --resume SESSION_ID
```

A locally usable saved default opens a **fresh** session, never an implicit resume. Missing or invalid defaults and missing prerequisites lead to **Connection setup**, with no session or usable composer. An ambient `OPENAI_API_KEY` is not a saved TUI choice; ordinary line-oriented commands retain their implicit API route when no route is selected or saved. Explicit route flags apply only to the current invocation.

Choose an account and model, then **Complete setup** saves that default before opening chat. Only an explicit ChatGPT login opens the browser; sign-in is retained in the private store, independently of the default. Choose an existing trusted account for custom routes and supply its credential variable in the shell. API/custom setup accepts no key text. If login is canceled, wait for it to finish before trying again. If configuration changed during review, reload/reselect the route. A failed save leaves setup without a session; a successful save followed by failed session open leaves the default saved, without an automatic retry.

Local readiness does not establish remote authentication, model access or tool compatibility. Setup does not automatically fetch the catalog or send probes or inference. If access is rejected, repair the original account explicitly or select a new route for a new session. After inspecting the failed attempt, submit a fresh instruction yourself; there is no hidden route switch or prompt resubmission.

Like `chat`, submitting a prompt calls the selected provider. This is not an offline provider mode. Supported options are `--resume SESSION_ID`, `--provider`, `--endpoint`, `--model`, `--workflow auto|direct`, `--workspace direct|worktree`, and `--auto-write` (fresh sessions only). Project checks use the existing `THRAS_PROJECT_CHECK` configuration and permission gates.

**Optional auto-write:** start a fresh session with `thras tui --auto-write`, `thras chat --auto-write`, or `thras run --auto-write 'task'`. The shared broker authorizes only otherwise-valid direct main-agent file edits; it records session authorization rather than a human approval, retains checkpoints and durable outcomes, and shows completed before/after changes. The TUI status identifies the active edit mode. Nested Code Mode and child-session edits, restore, commands and Git retain their existing policy. The flag is not a saved default: resume (including switching to a saved session) returns to per-edit approval, and combining `--auto-write` with resume is refused. `--non-interactive` still blocks actions that need individual approval; it does not revoke an explicit auto-write grant.

Resume by ID from the original workspace retains the saved provider/account/model route and exclusive session ownership; a busy session is refused, not taken over. Reopening alone starts no turn, advances no human gate, and replays no action. Missing tool results are shown as **unknown**, never assumed successful or automatically retried or rolled back: inspect the workspace before giving a fresh instruction. Conversation history is restored for the next instruction and remains readable in the CLI; the TUI does not offer a full restored historical-transcript view.

- **Enter** submits composer input only while idle; during a turn it cannot approve or enqueue another turn. Continue drafting while the turn streams.
- **Page Up / Page Down**, **Home / End** navigate the transcript without restarting a turn. Resize reflows retained text and preserves the draft.
- A pending action names its call ID. **Ctrl-R** explicitly focuses its exact quoted pre/postimage or command and warning. **Esc** returns to the composer. Long reviews have their own scrolling; reach the end before approval is enabled. A too-small or canceled review cannot authorize an action.
- Only in the focused review, **y** approves and **n** denies that one request. Pasted decisions are ignored. **Tab** enters an optional reason; `y`/`n` are then ordinary text, and **Enter / Tab** returns to decision focus without deciding. Reasons are labeled **local-only**: retained in the current UI, not written to the model conversation or durable approval receipt.
- **Ctrl-S** requests Stop for the active turn without leaving the TUI. The status stays **stopping** until shared core cleanup returns a terminal outcome; cancellation does not undo effects. Inspect the transcript, then submit a fresh instruction to continue in the same session. Stop also cancels a pending review, is harmless at idle, and preserves the composer draft.
- **`/help`** lists implemented local commands; unknown slash commands are refused locally, not sent to the model. **Esc** closes a secondary screen and returns to the transcript.
- **`/sessions`**, while idle, browses up to 20 saved-session summaries from a bounded scan of at most 256 candidate headers. Use **↑ / ↓** and **Enter** to select a session; selection revalidates the saved workspace/route and exclusive ownership before releasing the current session. It submits no model turn, advances no gate, and returns to per-edit approval—even when selecting the original auto-write session again. A busy target leaves the current session intact. A truncated list is not a complete archive or a globally newest-session guarantee; use `thras tui --resume ID` for another known ID.
- **`/provider`** inspects the active ChatGPT identity and pinned route. Choose **Save as default** to affect future TUI and ordinary CLI sessions without opening or repinning one, or **Open new session** to use the selection without saving it. A session opened from setup or route switching uses per-edit approval; route actions confer no editing, command or Git authority. **`/login`** opens browser sign-in; **`/logout`** confirms disconnection of the active ChatGPT account and distinguishes local disconnection from confirmed remote revocation. These commands require idle state.
- **`/context`**, **`/trace [REFERENCE]`**, and **`/agents`** show bounded context/skills/MCP information, retained tool evidence and child-session status. **`/workflow [RUN_ID]`** inspects workflow/ticket state and can review and decide an exact pending commit proposal while idle. It does not continue the runner or grant push authority; use the CLI for push.
- **Ctrl-D / Ctrl-C**, SIGINT and SIGTERM cancel active work and wait for its terminal outcome before closing the shared session and restoring the terminal.

The bounded presentation bridge coalesces adjacent transient deltas and may cap a live preview, with a visible notice and reliable complete response/terminal-text fallback. Decisions and tool/turn outcomes are not discarded under pressure. Terminal controls and bidi controls in model/tool/review text render as escaped text. CLI commands and JSON/JSONL formats are unchanged.

Production-entrypoint PTY evidence and limits: [streaming/review](../.scratch/m9-full-screen-tui/02-stream-review-evidence.md), [Stop](../.scratch/m9-full-screen-tui/03-stop-evidence.md), [resume/no replay](../.scratch/m9-full-screen-tui/04-resume-evidence.md), [shared auto-write](../.scratch/m9-full-screen-tui/05-auto-write-evidence.md), [local commands/session selection](../.scratch/m9-full-screen-tui/06-commands-evidence.md), and [combined auto-write/switch verification](../.scratch/m9-full-screen-tui/05-06-integration-evidence.md). This is deterministic offline development evidence, **not M9 live acceptance or pilot authorization**.

### ChatGPT plan route (provider preview)

Use a separate, explicit route for new sessions without an OpenAI API key:

```sh
thras accounts login openai
thras models list --provider chatgpt
thras run --provider chatgpt --model MODEL_ID 'Explain this code'
thras chat --provider chatgpt --model MODEL_ID
```

Choose a listable slug from the first column. Listing fetches the current catalog but does not establish tool compatibility. `thras models probe --provider chatgpt --model MODEL_ID` explicitly requests one synthetic tool call without executing it; this uses plan capacity. You can also configure a named or default `chatgpt-plan:active` route as in the [configuration example](spec/0001-go-coding-harness/fsd.md#15-configuration). It always uses the active account and fixed OpenAI origin. This route requires an eligible account/workspace and OpenAI preview access. Review plan and purchased-credit settings at [ChatGPT Settings → Usage](https://chatgpt.com/settings/usage); Thrasymedes does not control those settings or fall back to the API-key route. Access is renewed on the same registration when needed. `thras resume SESSION_ID` uses the saved ChatGPT account, endpoint, and model without consulting the catalog or requiring provider/model flags.

Use `thras accounts list openai` to view saved non-secret account IDs and the active registration. `thras accounts use openai --account ACCOUNT_ID` explicitly activates a saved account; only that account is used for catalogs, refresh, and requests. `thras accounts login openai --new` saves another registration without replacing the current one. `thras accounts logout openai` revokes and clears only the active account's credentials and does not activate another; if remote revocation cannot be confirmed, disconnect the app in ChatGPT Settings. To reauthorize a saved account, first activate it with `thras accounts use openai --account ACCOUNT_ID`, then run `thras accounts login openai --account ACCOUNT_ID`. A session cannot be resumed under a different account; switch manually to its original account.

**Sign-in and privacy.** The browser flow sends you to OpenAI for sign-in and consent. Thrasymedes keeps your verified account identifier, registration, and tokens in an owner-only local credential file under `thras/` in `XDG_CONFIG_HOME` (when absolute) or your platform's user configuration directory. The store must be outside the workspace. The account token goes to OpenAI for catalog and inference; the inference request includes your instructions, relevant conversation history, and broker results, which may contain workspace content. Private local session logs retain conversation and tool events, but not login tokens. Only run model requests with workspace content you are allowed to share. See [OpenAI’s privacy policy](https://openai.com/policies/privacy-policy/) and [ChatGPT sign-in terms](https://openai.com/policies/sign-in-with-chatgpt-terms/).

### Custom Chat Completions endpoints

Configure trusted endpoints in `~/.config/thras/config.yaml`. The file and its containing user directories must be owned by the current user and not writable by group or others; an in-workspace file cannot authorize a destination. Use HTTPS for remote endpoints or numeric loopback HTTP for local endpoints. Set each referenced environment variable to that endpoint's credential; do not put values in YAML or reuse references or key values across distinct custom origins.

```yaml
schema: thras.config/v1
# Optional: model: {default_route: custom-a}
providers:
  lab-a: {kind: openai-chat-completions, base_url: http://127.0.0.1:8000/v1}
  lab-b: {kind: openai-chat-completions, base_url: http://127.0.0.1:8001/v1}
accounts:
  gateway-a: {endpoint: lab-a, credential: 'env:LAB_A_KEY'}
  gateway-b: {endpoint: lab-b, credential: 'env:LAB_B_KEY'}
routes:
  custom-a: {account: gateway-a, model: vendor/coding-model}
  custom-b: {account: gateway-b, model: vendor/coding-model}
  coding: {account: gateway-a, model: vendor/coding-model}
```

Replace the example model IDs with models that support Chat Completions streaming and the tools you intend to use. `thras models list --endpoint lab-a` fetches that endpoint's catalog, not its tool capabilities. `thras models probe --endpoint lab-a --model vendor/coding-model` makes one opt-in inference request to verify a synthetic tool call without executing it. A successful probe is evidence for that endpoint and model, not a guarantee for other tools or models. Select the endpoint and its model explicitly with `thras run --endpoint lab-a --model vendor/coding-model 'Explain this code'` or the equivalent `thras chat` flags. An explicit model ID works even when the endpoint does not support listing.

Legacy `round_robin` routes are no longer supported. Selecting one explicitly or as `model.default_route` fails before network access with migration guidance; no member is selected and old cursor files are left untouched. Existing sessions created from a former pool still resume on their pinned account, endpoint, and model when that concrete route remains configured.

If custom accounts share a provider limit, give them the same non-secret `quota_scope` in their account entries. Without one, the scope is the endpoint origin and configured account; the ChatGPT plan uses one app-wide scope. HTTP 429 and recognized inference-stream limits record a local observation, not a remaining-quota estimate. The CLI persists the cooldown across invocations using the same private local state. `Retry-After` accepts seconds or an HTTP date, capped at five minutes of local cooldown, with a one-second default and at most five seconds of inline waiting. A cooling selected route fails without switching to another endpoint; direct inference and probes cannot bypass a shared cooldown either. This is not a distributed quota tracker.

An API-key invocation with no explicit model and no identifiable configured default can still start if the ambient YAML is malformed. Use `--provider openai` to explicitly ignore user route configuration. A selected named or configured default route never falls back on setup, authorization, or inference failure.

Run `go test -vet=off ./...` from the Thrasymedes checkout for the deterministic suite without live credentials. Run `go vet ./...` separately; known baseline diagnostics are recorded in the [integration review evidence](../.scratch/m9-full-screen-tui/review-fixes-evidence.md). See the [M3 BUG-04 evidence](../evals/bug-04/m3-evidence.md) for the scripted compaction and crash/resume gate.

`run` sends one instruction. `chat` starts a session and sends one turn per non-empty stdin line; EOF exits. `resume SESSION_ID` opens an existing session and waits for a new line before calling the model. Without an ID, `resume` selects the most recently written session in your state directory. Run it from the original workspace with the same `THRAS_PROJECT_CHECK` argv (or leave it unset if originally disabled). Omit `--provider` and `--model` to reuse the session’s pinned route. OpenAI API-key sessions require the original `OPENAI_API_KEY`; the header stores only an opaque fingerprint of that key. ChatGPT plan sessions require the original signed-in registration, not the original token. Both line commands stop on a failed, cancelled, or approval-blocked turn. They write prompts and the session ID to stderr. With `--output jsonl`, stdout streams task events; `--output json` returns an array of results for `chat` and `resume`, and one result for `run`. If `chat` or `resume` reaches EOF without a non-empty instruction, JSONL prints a `session.idle` status with the real session ID and JSON returns it as the sole array entry. No turn is created and no model is called. Structured setup and log failures are `cli.error` records with a `phase`, separate from task events.

### Adaptive planning

When routing selects investigation, specification, or ticket planning, the CLI drafts only those phases with read-only workspace tools. An investigation-only request returns findings without starting a writer. A draft that needs a concrete decision stops for clarification. Inspect the draft with `thras gate show ID`; to revise, reject it (or let it become stale) and use `thras resume --revise-plan 'feedback' SESSION_ID`. Approve the exact fingerprint with `thras gate approve ID plan_alignment FINGERPRINT`, then resume to start the first ready ticket. Changed planning inputs require a fresh draft. Edit, QA, commit, and push approvals remain separate.

### Serial ticket workflows

From the workspace, pass `thras workflow run --non-interactive workflow.json` a manifest with workspace-relative ticket/spec and standards files. Omit `--non-interactive` to allow ordinary terminal prompts for edits and, in plain directories, project checks. QA still requires a separate decision. In a conventional Git checkout, each edited and QA-accepted ticket pauses at a commit proposal before the next ticket or final completion. Use `thras commit approve --session IMPLEMENTATION_ID --fingerprint FINGERPRINT` from that checkout to execute just the reviewed commit, or leave it pending. Read-only tickets and plain-directory workflows require no commit.

```json
{
  "standards": ["AGENTS.md"],
  "tickets": [
    {"id": "parser", "spec": "parser.md", "acceptance": ["Parse empty input"]},
    {"id": "cli", "depends_on": ["parser"], "spec": "cli.md", "acceptance": ["Report empty input clearly"]}
  ]
}
```

The runner dispatches the first ready ticket in manifest order. Each ticket has a fresh implementation session and a separate read-only review session. `WAITING_APPROVAL` (exit code `3`) prints the QA gate ID and fingerprint, alongside the workflow run ID. Inspect the gate and its referenced review before deciding:

```sh
thras gate show GATE_ID
thras review show REVIEW_SESSION_ID
thras gate approve GATE_ID qa FINGERPRINT  # or: thras gate reject GATE_ID qa FINGERPRINT
thras workflow resume --non-interactive RUN_ID
```

Resuming without a decision does not approve anything. Rejection retains work; `thras workflow resume --correct RUN_ID` continues that ticket's implementation and requests a fresh review and QA decision. An interrupted attempt with no recorded outcome is not replayed. The next ticket receives a handoff with references and historical check receipts, not the earlier transcript or approval authority. Git-backed ticket writers pause at the implemented per-ticket commit boundary; they do not publish automatically.

### Adaptive workflow selection

New turns default to `--workflow auto`. A typo fix or an unclassified request starts with one implementation unit; routing does not call the model. Recognizable signals for scope or uncertainty can select additional phases. Posture (`focused`, `standard`, or `controlled`) is recorded separately. For example, a typo fix in a production credentials guide can still be `controlled`.

```sh
thras run 'Fix typo in README'
thras run --workflow direct 'Fix typo in production credentials guide'
thras workflow explain
thras workflow explain --session SESSION_ID --task TASK_ID
```

`workflow explain` prints the saved decision as JSON from the original workspace. By default it selects the latest session (like `resume`) and its latest task; use `--session` and `--task` to inspect an earlier decision. It does not load current preferences or use a provider and works after compaction. `--workflow direct` removes only optional phases from the plan; it does not change posture, workspace mode, or broker permissions. It applies to new turns in that invocation, not to already recorded tasks.

An active scoped preference can request an optional phase with `workflow_phase: review` (also accepts `code-investigation`, `grill`, `spec`, `tickets`, or `qa`). Use the existing `--pref-task`, `--pref-language`, and `--pref-path` inputs where a preference requires them. Preference prose remains advisory; conflicts and scope mismatches do not route. Selected planning phases can produce read-only drafts and an exact plan-alignment gate before the serial ticket runner starts. Posture and routing do not themselves grant edit, QA, commit or push authority.

All three commands can read files and propose replacements of existing regular UTF-8 files. An edit shows the workspace, target and complete quoted before/after contents on stderr. Type `yes` and press Enter to approve just that proposal. Stdin and stderr must refer to the same terminal; stdout can be redirected independently. JSONL approval events identify the request, tool and decision without the rendered review or prompt. `--non-interactive` or unavailable approval records the blocked request and exits **3** (`approval_required`), including for nested edits. Denied or stale edits leave the file unchanged and return a refusal to the model. Cancellation exits **130** and does not undo published changes.

For a multi-file task, use `thras run --workflow direct --model-rounds 7 'Rename an export across packages'` to allow one extra model response for that run. The default remains six. This option is not available with delegation, chat or resume, and does not change the two-minute deadline or edit approvals.

### Lightweight delegation

Use `thras run --delegate 'Inspect the parser and its tests independently, then report what you found'` to let a one-shot coding task delegate. The parent waits for up to two read-only jobs (explorers or one reviewer), or one scoped writer. A writer needs a fresh terminal approval for each edit; noninteractive runs cannot approve writes. Reviewers see pinned evidence from a completed writer under that parent, not its transcript. The writer owns the patch and its checkpoints.

From the same checkout, run `thras delegate status SESSION_ID` with a parent or child ID to inspect lineage, outcomes, evidence references, and provider usage without contacting a provider. A missing usage field (or `null`) means unknown, not zero. Cost is unknown without trustworthy pricing. Children cannot be resumed; an interrupted edit without a recorded result has an unknown outcome and is never replayed automatically. Checkout leases coordinate Thrasymedes processes, not independent editors or commands. See the [M7 scripted gate](../evals/m7/README.md) for reproduction and evidence.

### Workspace review and TypeScript navigation

```sh
thras git status                    # live checkout, including your changes
thras diff --session SESSION_ID     # this session's attributable approved edits
thras checkpoint list --session SESSION_ID
thras undo --checkpoint CHECKPOINT_ID
thras project                       # read-only Node metadata, not runnable checks
thras lsp --enable-lsp references packages/app/src/index.ts 0 10
```

Run session-scoped commands from the original checkout. `git status` shows staged Gitlink changes but not dirt inside nested submodule checkouts; it does not run external Git filters. Undo is direct-mode only and restores one matching checkpoint; it never resets Git or updates the index. If a file differs from the recorded postimage or an operation has an unknown outcome, inspect the file manually. Resume never retries interrupted writes.

`thras run --workspace worktree 'Fix the bug'` and `thras chat --workspace worktree` create a separate branch and checkout at the current commit. The CLI reports the retained path on stderr. `cd` there to resume or review. Use `--session SESSION_ID` with `git status`, `project`, or `lsp` there. Local dependencies, ignored files, and uncommitted changes are not copied.

In direct Git checkouts and managed worktrees, model-requested project checks, language servers, and MCP calls are unavailable from task start because their Git effects cannot be confined. Neither a check approval nor a reviewed MCP grant changes that. Brokered reads and approved edits still work. Run verification independently outside the managed task. Plain directories keep the usual tool rules.

For plain-directory tasks, pass `--enable-lsp` again on each `run`, `chat`, or `resume` that needs it. The standalone developer command `thras lsp --enable-lsp` is also available in Git checkouts. Use a trusted installed `typescript-language-server` on `PATH` outside the checkout; the CLI installs nothing. The server can load the project's TypeScript toolchain and is not sandboxed. Positions are zero-based UTF-16. Standalone operations are `definition`, `references`, `hover`, `document-symbols`, `workspace-symbols`, and `diagnostics`. LSP is not available inside Code Mode. See [TS-01 and its gate evidence](../evals/ts-01/README.md).

### Skills, tools and project context

- `thras resources explain` shows the user config and workspace-root `AGENTS.md` sources, recognized conflicts, and discovered workspace skill metadata. Conflict checks are local and deterministic: keyed declarations and literal negations are checked; arbitrary prose is not. `thras resources skill NAME [REFERENCE]` reads a selected skill or bundled reference. Pass `--skill NAME` on `run`, `chat`, or `resume` to include that skill in the session's guidance. Reading one grants no tool authority.
- `thras mcp load NAME --stdio /absolute/server [ARGS...]` or `thras mcp load NAME --http URL` explicitly starts discovery. Review and approve the displayed configuration and tool inventory on the terminal. Use `thras mcp list` to inspect grants or `thras mcp revoke NAME` to remove one. Grants are for the selected workspace; new or changed tools require another review. Only install trusted servers: stdio servers run as your user outside the workspace sandbox, and reviewed tools can receive model-supplied arguments without another prompt.
- Documentation fetching is off by default. Pass `--docs-host docs.example.com` (repeatable) for an invocation that needs it. The broker allows only those HTTPS hostnames, blocks local destinations and redirects, and does not send credentials. Ordinary query strings are allowed; known credentials in a URL are refused before fetching. Fetched text is untrusted evidence.
- `thras memory add --id ID --kind fact --source PATH --text TEXT` explicitly saves a local fact tied to a workspace file. Use `memory inspect`, `memory update`, `memory review`, `memory recall`, or `memory forget` to manage it. A changed source makes the record stale until reviewed; stale records do not go to the model.
- `thras prefs edit user|project FILE` installs a validated preference document. `thras prefs explain` reports what applies now and why. `thras prefs explain --session SESSION_ID` reads the session’s last recorded explanation, including conflicts and hard policy limits, without re-reading current preference files. For scoped preferences, pass `--pref-task`, `--pref-language`, or `--pref-path` when starting a session. Use `--pref-task-file` for an explicit temporary preference document. Preferences never change approvals.

See the [M5 coding fixture](../evals/m5/README.md) for the deterministic acceptance gate.

### Context budgets

`thras context --explain SESSION_ID` reads the session from its original workspace without contacting the provider. It shows the current budget, the estimated input by contributor, and any compaction checkpoints. Provider-reported token usage is recorded separately; the estimate is one token per byte of the projected input. When the exact route has no configured limits, the CLI applies a 64 KiB local input ceiling, not an inferred provider window.

Add `context_limits` to the trusted user config above to opt into route-specific limits:

```yaml
context_limits:
  - provider: openai-chat-completions
    endpoint: "lab-a http://127.0.0.1:8000/v1"
    account: gateway-a
    model: vendor/coding-model
    context_window: 128000
    output_limit: 4096
    soft_percent: 75
```

For custom endpoints, copy the pinned endpoint identity (name and base URL) and account from the session route. For `chatgpt`, use `https://api.openai.com/v1` and the account selected for the session. For `openai`, use that same URL and the session header’s `credential_fingerprint` as the account; never put the API key in YAML. Configured windows reserve the output allowance and 1,024 tokens for framing. The ChatGPT plan API does not accept an output-cap field; its configured allowance reserves budget locally. Correcting a limit applies when you next reopen the same route.

`thras compact SESSION_ID` asks the pinned provider to replace older resolved exchanges with a summary without starting a turn. The original journal stays intact. A compaction attempt does not execute tools; later turns can use `read_evidence` to page through retained results or traces by reference.

### Handoffs

```sh
thras handoff save --decisions 'Keep the current route' --next 'Add a regression test' SESSION_ID
thras handoff show HANDOFF_ID
thras run --handoff HANDOFF_ID 'Continue with the regression test'
```

Save after a completed turn. Use `--check RUN_ID` (repeatable) to attach selected historical check receipts. Import starts a new session in the original workspace on the original route. It carries the handoff, not the source conversation, prior approvals, or a claim that the checks still pass.

### Alignment decisions

When workflow routing selects alignment, the task stops before contacting the model. `WAITING_APPROVAL` exits with code `3` and shows the gate ID, action, and fingerprint. From the same workspace, use `thras gate show ID` to inspect it and `thras gate approve ID alignment FINGERPRINT` or `thras gate reject ID alignment FINGERPRINT` to decide. `thras resume SESSION_ID` does not decide a pending gate. After explicit approval, resume starts the pinned task at most once. A gate with a recorded start but no outcome is reported as `UNKNOWN` and is not replayed. A newly discovered sensitive edit may raise posture to `controlled` and stop at a `sensitive_edit` gate, even with `--workflow direct`. Approving that gate does not authorize any edit; the ordinary diff approval is still required.

Run `thras review run --spec TICKET_FILE [--standards AGENTS.md] SESSION_ID` to review a completed work unit in a fresh, read-only session. The reviewer receives the attributable patch, spec, standards, and historical check receipts, not the implementation conversation. `thras review show REVIEW_SESSION_ID` displays the pinned inputs and separate advisory findings for spec compliance and code quality.

### Separate Git publishing approvals

- Local commit: `thras commit propose --session IMPLEMENTATION_ID --review REVIEW_ID --message MESSAGE`, then `thras commit approve --session IMPLEMENTATION_ID --fingerprint FINGERPRINT`. The proposal shows the candidate tree and distinguishes historical checks from a check of that exact tree.
- Push: `thras push propose SESSION_ID BRANCH COMMIT_SESSION_ID...` pins the GitHub HTTPS origin and all outgoing commits. Use an explicit `THRAS_GITHUB_TOKEN` when authentication is required. `thras gate approve GATE_ID push FINGERPRINT` records consent; `thras push execute GATE_ID FINGERPRINT` executes only that update.
- Pull request: `thras pr prepare --help` describes the read-only handoff for already-published branches. It prints the repository, branches, observed commit IDs, title, and body. Verify the head in GitHub and open the PR manually. The CLI does not create PRs, even from older approvals: GitHub does not expose an atomic expected-head condition.

Neither publishing action follows from a local commit or from approval of the other action. See the [M6 acceptance runbook and evidence](../evals/m6/README.md).

### Code Mode and project checks

`run`, `chat`, and `resume` automatically offer Code Mode when a macOS cgo build verifies its Seatbelt worker. The agent can batch reads, propose individually approved edits, and summarize completed same-session check logs. It cannot run shell, Git commands, or project checks from the worker. Each run is limited to 25 nested calls, 60 seconds (including approvals), and an 8 KiB model-facing result. If verification fails, the CLI explains why, withdraws Code Mode for the rest of that invocation, and keeps direct tools available. A new invocation can verify again. The worker has a soft heap target, not a hard memory quota. A stalled host filesystem operation can delay the final receipt past the worker deadline.

Use `thras trace show TRACE_ID` to inspect the saved source, nested results, approvals, and any unknown outcomes without contacting the provider. Completed edits are not rolled back on failure. Resume never replays scripts; asking the agent to reuse a saved `script_id` from the same session starts a new run and requires fresh edit approvals.

Model-requested project checks are available only in plain directories. New sessions discover the root npm `test`, `build`, and `lint` scripts without running them. An approval shows the exact saved script body and command. The CLI runs that pinned body with `/bin/sh` and a PATH that includes `node_modules/.bin`; it does not invoke npm's pre/post hooks, load `.npmrc`, or set npm lifecycle variables. Resume retains the saved definitions. If a definition changes, start a new session to rediscover it. Project checks run unsandboxed; approve them only in a trusted disposable workspace.

To configure a **manual project check**, set `THRAS_PROJECT_CHECK` from your shell to a JSON array containing an absolute executable path followed by its fixed arguments. For example, adjust the Node path for your installation:

```sh
THRAS_PROJECT_CHECK='["/opt/homebrew/bin/node","--test"]' thras run --output jsonl 'Fix the bug and request the project check'
```

Leave the variable unset to disable the manual check. The model cannot supply command arguments, an environment, or a working directory. Every request requires fresh approval of the quoted argv and workspace. The check runs directly in that workspace without a shell wrapper, with an empty environment and stdin from `/dev/null`. If the check needs to find another executable, account for the lack of an inherited `PATH` or other environment variables.

**Approve only in a trusted, disposable workspace.** The check runs with your privileges and is not OS-sandboxed. Approval covers the invocation, not a snapshot of the executable or project code. An empty environment does not prevent that code from accessing your files or the network.

The session records each approval and observed check result, including the run ID, exit code or signal when available, and up to 8 KiB of combined stdout and stderr with truncation indicated. Text prints the result and quoted output; JSONL streams the structured tool result; JSON returns the task summary and session ID. A failed check or failure to start is a tool result, not necessarily a failed turn. The check has a 10-second timeout and a one-second output-drain limit. Cancellation or timeout signals the active process group, including while output is still draining after the launcher exits. It does not undo effects, or guarantee cleanup of detached jobs or jobs left behind after normal exit.

Sessions are private JSONL logs under `${XDG_STATE_HOME:-$HOME/.local/state}/thras/sessions/`, outside the workspace. The log restores conversation and recorded tool results as context, not as work to execute. If a durable tool start has no result, `resume` reports an unknown outcome: inspect the workspace before giving a fresh instruction. No action or approval is replayed. A busy session or a log with an unterminated final record is refused without appending. Older logs without a session header or (for the OpenAI API-key route) a credential fingerprint cannot be resumed.

The broker supports plain directories, conventional Git checkouts, and session-verified Thrasymedes worktrees. It rejects unmanaged linked checkouts, bare repositories, links, and access to Git metadata. Edit publication uses an atomic replacement that retains basic permission bits, not inode identity, ACLs or extended attributes. Keep the workspace in place; the stale-file checks detect changes made while reviewing, but replacement is not compare-and-swap against a concurrent writer. This is not an OS sandbox.
