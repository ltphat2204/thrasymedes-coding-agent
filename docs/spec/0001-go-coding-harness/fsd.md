# FSD-0001 — Thrasymedes functional specification

**Status:** Draft · **Revision:** 0.31

Describes behavior and interfaces for the [system requirements](srs.md). The [ATS](ats.md) defines acceptance evidence. See the [SAD](sad.md) for component architecture and shared interfaces. Section numbers from RFC-0001 v0.9 are retained for traceability. Code samples are design illustrations.

## 2. User-facing outcome: CLI first, TUI after core

**Explicit delivery order:** implement a non-full-screen CLI (`thras run`, `thras chat`, `thras resume`, inspection commands), complete and stabilize the coding harness core (agent loop, provider integration, Code Mode, sessions/context, resources, personalization and adaptive workflow), and **then** implement an event-driven full-screen TUI. Both interfaces use one application service, one session store, one policy engine, and one event model. TUI is not optional for the finished product. Internal M9 TUI acceptance precedes the TUI-first M8.5 developer pilot; see [ADR 0022](../../adr/0022-verify-tui-before-the-developer-pilot.md).

The initial CLI streams progress as plain text without terminal screen ownership. `--output text|json|jsonl` supports scripting and deterministic automation; `--non-interactive` fails closed on approval requests. The TUI later adds panes, streaming navigation, approval prompts, context meter and trace inspection, without changing the agent loop.

The expected CLI experience:

```sh
thras chat            # REPL-like line-oriented CLI; NOT a full-screen TUI
thras run --model primary 'Investigate and fix failing parser tests'
thras resume          # reopen last session
thras sessions list
thras context --explain SESSION_ID  # local context and budget inspection (M3)
thras compact SESSION_ID            # manual compaction on the pinned route (M3)
thras handoff save ...              # save a developer-authored handoff (M3)
thras handoff show HANDOFF_ID       # inspect the local handoff
thras run --handoff HANDOFF_ID 'Implement the next work unit'  # start fresh on the source route
thras trace show <trace-id>    # inspect a saved Code Mode run
thras tools list
thras skills list
thras mcp list
thras doctor                   # credentials, runtime and configuration checks
thras providers list          # configured adapters
thras providers test primary  # opt-in small live API request (may incur cost)
thras accounts login openai   # browser sign-in for ChatGPT plan usage (M1)
thras models list --provider chatgpt
thras models list --endpoint lab-a
thras run --provider chatgpt --model MODEL_ID 'Fix parser timeout'
thras run --endpoint lab-a --model vendor/coding-model 'Fix parser timeout' # explicit custom route (M1)
thras run --output jsonl 'Fix parser timeout'
thras git status [--session ID]  # live checkout status, not attribution
thras diff --session ID           # agent-only patch, separate from user edits
thras review                     # interactive CLI diff review (M6)
thras checkpoint list --session ID
thras undo --checkpoint ID      # direct, conflict-aware restore; never reset --hard
thras run --workspace worktree 'Refactor a module'
thras project [--session ID]    # read-only Node workspace discovery
thras git propose                # bind exact diff/commit tree to a proposal
thras git approve PROPOSAL_ID FINGERPRINT  # approve one exact Git action
thras lsp --enable-lsp references PATH LINE CHARACTER # zero-based UTF-16 position
thras memory recall 'auth decisions'
thras run --delegate 'Inspect and fix the pagination bug' # opt into foreground child sessions (M7)
thras delegate status SESSION_ID # inspect recorded child scopes, outcomes and usage (M7)
thras prefs list                 # inspect explicit personal/project preferences
thras prefs explain              # why each preference is active
thras workflow explain           # selected path, posture and routing reasons
thras run --workflow direct "Fix flaky tests"  # skip optional phases only
thras tui                     # future full-screen UI, only after core stabilization
```

### Opt-in model response budget

`thras run --workflow direct --model-rounds 7 'Rename an export across packages'` opts that one foreground coding run into seven model responses instead of six ([ADR 0021](../../adr/0021-opt-in-to-a-seventh-coding-response.md)). Reject any other value, other commands, automatic workflow or delegation with a usage error before provider setup. The choice is not persisted as a session setting or inherited on resume. `task.started` records `model_response_limit: 7` for the opt-in only. The existing two-minute deadline, tool budget, per-edit approvals, and refusal to dispatch a final-response tool call without a remaining response are unchanged. This is a coding-loop ceiling, not a promise about how many provider requests other services (such as compaction) might need.

Example model tool call (the model supplies the source, Thrasymedes saves it before running):

```js
// saved as a code.saved event in the private session journal
const paths = ['pagination.cjs', 'pagination.test.cjs'];
const inspected = paths.map(path => {
  const result = tools.read({ path });
  return { path, read: !result.error };
});
return { inspected };
```

Only the bounded script summary and receipt go back to the **model**. Source and retained tool outcomes live in inspectable session artifacts. This is a *single Code Mode invocation*, not multiple round trips through the model. Any project check is a separate direct tool call.

**Note:** Code Mode is **not unique to Thrasymedes**: current Pi and OpenCode provide it. The purpose of owning it is to tune execution semantics, logging, context budgets, and permissions in Go.
## 6. Model Provider Layer — P0, a real execution path

**Decision:** Thrasymedes calls model provider APIs directly through **thin provider adapters in Go**, using official Go SDKs for transport/API fidelity. The model is *not* Pi, Claude Code, Codex or a subprocess. The adapter only translates protocol/streaming; the Go agent loop owns the request→tool→result→next-request cycle.

### 6.1. Supported adapters, libraries and delivery

| Adapter | Wire API / SDK | Minimum contract | Delivery |
|---|---|---|---|
| `openai` | **Responses API**, [`openai/openai-go`](https://github.com/openai/openai-go) | Streaming, brokered function-call continuation, usage/cache information, cancellation | M0 API key; M1 adds Sign in with ChatGPT |
| `custom-compat` | **OpenAI-compatible Chat Completions API** (per-endpoint HTTP/compatible client) | Streaming, brokered tool continuation, live catalog where supported, capability probes, independent endpoints | M1 |

M1 adds only the ChatGPT plan route and custom Chat Completions endpoints, per [ADR-0008](../../adr/0008-use-chatgpt-plan-for-openai-inference.md). The M0 OpenAI API-key path remains unchanged. Both M1 protocols require conformance tests; listing a model or calling an endpoint OpenAI-compatible does not guarantee usable tool calling. Fail clearly on missing credentials, invalid model IDs, unsupported tool calling, or incompatible context length.

### 6.2. Canonical provider boundary

```go
type ModelProvider interface {
    ID() string
    Capabilities(model string) ModelCapabilities
    Stream(ctx context.Context, req ModelRequest,
        emit func(ModelEvent) error) (ModelTurn, error)
}

type ModelRequest struct {
    Model           string
    System          []ContentPart
    History         []ModelMessage
    Tools           []ToolDefinition
    MaxOutputTokens int
    Temperature     *float64     // only when supported
    ProviderOptions json.RawMessage // validated, provider-scoped
}

type ModelTurn struct {
    Message    ModelMessage  // final reconstructed assistant content
    ToolCalls  []ToolCall    // complete, schema-validatable arguments
    StopReason StopReason    // final | tool_calls | limit | refusal | error
    Usage      Usage        // input, output, cached, total when reported
    RequestID  string
}
```

`ModelEvent` includes `text.delta`, `reasoning.metadata`, `tool.delta`, `usage`, `completed` and `failed`; adapters assemble partial tool arguments before dispatch. Model adapters must preserve **provider-specific opaque continuation data** (e.g. Responses reasoning continuation items) without pretending those fields are generic text. Such data may need to be retained for correct next-turn requests; storage and log redaction must treat it as sensitive. Reasoning content is not presumed available, and sensitive/hidden reasoning must not be deliberately reconstructed or exposed.

**Capabilities are per model, not just per provider:** tools/function calling, stream support, context window, output limits, reasoning options, images, prompt-cache support. Unknown limits are not invented: a configured limit or provider metadata must be present for precise budget planning. Optional features degrade explicitly or are disabled with a clear error.

### 6.3. End-to-end sequence — normal tool call / Code Mode

```mermaid
sequenceDiagram
    participant U as CLI / future TUI
    participant A as Go Agent Loop
    participant C as Context Manager
    participant P as Provider Adapter
    participant R as Remote Model API
    participant B as Tool Broker
    participant W as Code Mode Worker
    participant S as Session / Trace

    U->>A: run task (model alias)
    A->>C: build prompt + tools + prefs
    C-->>A: context snapshot
    A->>P: Stream(ModelRequest)
    P->>R: authenticated API request
    R-->>P: text and tool-call deltas
    P-->>A: normalized model events + completed call
    A->>S: persist completed assistant turn / call IDs
    A->>B: invoke code/read/edit/... with policy
    opt tool is code
        B->>W: run saved script
        loop nested calls
            W->>B: invoke tool via IPC
            B-->>W: structured result / denial
        end
        W-->>B: aggregated output and trace reference
    end
    B-->>A: bounded tool result
    A->>S: persist result / trace / token usage
    A->>C: next context with result
    A->>P: continue model request
    P->>R: tool output in provider-specific envelope
    R-->>P: next response
    P-->>A: final text and usage
    A-->>U: stream result + final status
```

The **provider adapter cannot execute a tool**. Even if an SDK offers automatic function-calling helpers, Thrasymedes must disable/bypass those helpers and run its own broker. Code Mode returns an aggregated result into a **normal provider tool-result message**. All nested calls remain visible in the local trace but are not sent as individual provider tool messages.

### 6.4. Mapping protocol-specific tool messages

| Concept | OpenAI Responses | OpenAI-compatible Chat Completions |
|---|---|---|
| Model asks for action | `function_call` output item | Assistant `tool_calls` assembled from deltas |
| Harness supplies result | `function_call_output` item using call ID | `tool` message with the matching `tool_call_id` |
| Continuation | Resend history and needed opaque items for ChatGPT plan HTTP requests | Resend assistant calls and tool-result messages together |
| Usage | Provider-reported usage/cache fields when returned | Provider-reported usage when returned |

Model history is **harness-owned and durable**, with a provider-aware projection when making the next request. Never rely solely on server-side history: resume must work with stored canonical events plus necessary continuation metadata, or explicitly start a fresh valid request when the provider cannot continue.

### 6.5. Authentication, model selection and configuration

For new `run` and `chat` sessions, select a model on the explicitly active ChatGPT connection (`--provider chatgpt --model MODEL_ID`) or a named custom endpoint (`--endpoint ENDPOINT --model MODEL_ID`). `thras models list` fetches a live route-specific catalog independently; if a custom catalog is unavailable, an explicit model ID remains usable. A user-configured direct route remains supported, either via `--model ROUTE_ALIAS` or `model.default_route`. The provider resolves and pins the concrete endpoint, account and model before inference. Show the selected route without revealing credentials. Resume uses the saved identity even if defaults or catalogs change; an unavailable route or different active ChatGPT account fails before inference. Legacy `round_robin` aliases, whether explicitly selected or configured as the default, fail with migration guidance without network access or cursor writes. See the [configuration example](#15-configuration).

Config precedence: CLI option > trusted project `.thras/config.yaml` > user `~/.config/thras/config.yaml` > built-in defaults. Project config cannot silently override an account's trusted origin or credential source. `thras doctor` checks locally without inference; `thras providers test primary` opts into a live call that may incur cost. Do not import credentials from Claude Code, Codex, or Pi.

### 6.6. Provider request lifecycle and error policy

```mermaid
stateDiagram-v2
    [*] --> Ready
    Ready --> Requesting
    Requesting --> Streaming: headers and events
    Requesting --> Backoff: retryable pre-completion failure
    Streaming --> Complete: final response received
    Streaming --> Incomplete: interrupted / truncated
    Requesting --> Failed: auth, invalid model, bad schema
    Backoff --> Requesting: bounded retry
    Backoff --> Failed: retry exhausted
    Incomplete --> Reconcile: inspect persisted partial response
    Reconcile --> Requesting: safe fresh request, no tools executed
    Reconcile --> Failed: unknown continuation state
    Complete --> [*]
    Failed --> [*]
```

- Retry 429/5xx/timeouts with provider-specific backoff and jitter **only when response semantics permit**. Never dispatch incomplete streamed tool arguments. Persist a complete assistant tool-call turn before running any tool.
- On model stream interruption after tool execution, **do not repeat tools**; resume from persisted results and reconstruct the next request. No implicit provider-side auto-execution.
- Separate `max_model_turns`, `max_input_tokens`, `max_output_tokens`, total token budget, cost ceiling and per-request deadline. Provider-reported usage is authoritative when present; estimates are marked estimates. Cached tokens are measured separately; costs need explicit versioned pricing tables, not hard-coded assumptions.
- Record request ID, adapter/model, latency, stop reason, usage and error class for `thras trace` and `thras context --explain`. Do not persist authentication headers or private reasoning payloads in ordinary logs.
- **Provider conformance tests:** streaming text, fragmented tool JSON, multiple calls, normal result continuation, malformed arguments, cancellation, rate limit, model-not-found, missing API key, output limit, cache usage, resume after interruption. Integration tests gated behind opt-in credentials; most tests use recorded/mock provider streams.

### 6.7. Provider Management: dedicated early milestone (M1)

The provider module owns account credentials, model discovery, and route resolution. Protocol adapters stream requests and translate tool calls; the Tool Broker still has exclusive ownership of execution. See [M1](../../milestones/0002-provider-management.md) and [ADR-0008](../../adr/0008-use-chatgpt-plan-for-openai-inference.md).

| Entity | Meaning |
|---|---|
| `ProviderKind` | Protocol family: `openai-responses` or `openai-chat-completions` |
| `Endpoint` | Named service target with a trusted base URL and protocol |
| `Account` | Provider identity scoped to one endpoint, with its own credential reference and quota scope |
| `CredentialRef` | Locator, not secret material; protected local storage for ChatGPT tokens or a configured credential reference for custom endpoints |
| `ModelRecord` | Model ID scoped to the account and endpoint, with catalog provenance and separate capability evidence |
| `ModelRoute` | Pinned endpoint, account and model; may have a configuration alias |
| Active ChatGPT account | One explicitly selected local registration; distinct from the account pinned to an existing session |
| `QuotaScope` | Provider limit domain, distinct from a route or endpoint; multiple routes may share a limit |

**Requirements:**

1. Keep multiple verified ChatGPT registrations under distinct stable non-secret account IDs, with isolated credentials and at most one explicitly active registration. `accounts list` and `accounts use` expose only IDs and active state. Listing, refresh, inference and sign-out use only the active account; signing out clears it without affecting or activating another registration. Distinct custom endpoint origins require distinct credential references and key values even when they list identical model IDs. Validate the credential-destination configuration under the current user's ownership and outside the workspace.
2. `thras models list --provider chatgpt` or `thras models list --endpoint ENDPOINT` fetches a fresh catalog with the same credential as inference. Show ChatGPT's [listable model slugs](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference) or the named custom endpoint's `/models` IDs. If listing fails or is unsupported, report it without substituting cached or configured entries. An explicit custom model ID remains valid in configuration. Listing does not prove streaming or tool support or make an inference request. `thras models probe (--provider chatgpt | --endpoint ENDPOINT) --model MODEL` opts into one synthetic inference request to check for a completed probe tool call. It never executes the call or opens a coding session. The result is evidence for the tested model and endpoint, not a guarantee for every tool.
3. Quota has three independent sources: `provider-reported`, `locally-observed`, and `user-configured budget`. Unavailable quota stays `unknown`. Normalize reported input/output and cache usage, and estimate cost only with a maintained price source.
4. Report 401/403 with a remediation hint. Honor bounded cooldown on 429 without replaying tool effects. A plan-limit failure in a stream is not a completion. Never silently switch account, model, endpoint, or billing path.
5. Require explicit trust for custom origins, redact provider diagnostics, and do not forward credentials on redirects. Keep credentials out of config, prompts, session state, logs, and project-check processes.

**Sign in with ChatGPT.** Follow OpenAI's [registration and sign-in contract](https://developers.openai.com/siwc/token-sharing-open-source/sign-in): browser consent, loopback callback, PKCE, state and nonce validation, verified identity, and required plan permission. Store each registration locally under the user's control and expose a stable non-secret account ID. `accounts login openai` authorizes the initial active registration. `accounts login openai --new` saves a registration without activating it; `accounts use openai --account ACCOUNT_ID` switches to a saved registration explicitly. Refresh the active identity only. Sign-out revokes and clears the selected account's credentials without affecting or activating another registration. A session pinned to a different account fails before inference and tells the developer to switch manually to the original account. Show the ChatGPT plan and link to its usage settings. Follow [§3.1 of the sign-in terms](https://openai.com/policies/sign-in-with-chatgpt-terms/): no plan pooling, account rotation, or fallback. Only the provider controls permission to use purchased credits.

**Plan requests.** Send credentials only to OpenAI's documented endpoints. Follow the [Responses preview contract](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations): stream non-stored requests with local history and namespaced broker tools, without an HTTP `previous_response_id` or unsupported fields such as `max_output_tokens`. Keep local deadline and task budgets; do not claim a provider-enforced output cap on this route.

**Legacy custom route pools.** `round_robin` routes and their `authorized` pool declaration are unsupported. If selected explicitly or through `model.default_route`, fail during setup with a migration message directing the developer to select a direct provider or endpoint and model. Do not inspect pool members, access/update cursor files, contact a provider, select another route, or fall back. Leave old cursor files untouched. Existing sessions created through a former pool resume on the concrete account, endpoint, and model stored in their session header; removal of the pool alias alone does not invalidate that route.

**Local cooldowns.** Record 429s and recognized in-stream quota errors as `locally-observed` limits, independent of provider-reported usage and user-configured budgets. For a shared custom limit, set the same non-secret `quota_scope` on the related accounts. Otherwise scope a custom limit to the endpoint origin and account, and use one app-wide scope for the ChatGPT plan. Persist the failed scope's deadline in private local state outside the workspace. Accept `Retry-After` in seconds or as an HTTP date; use one second by default, cap persistence at five minutes and any cancelable inline wait at five seconds. While the selected scope is cooling, fail without selecting a different route; pinned sessions and probes obey the same cooldown. Neither waiting nor a provider failure retries inference, switches billing, or implies anything about remaining quota. Shared state applies only to CLI processes using the same private state directory.

See [§15](#15-configuration) for direct custom route configuration.

For provider conformance tests, stub network responses and cover each dialect independently: fragmented streaming, out-of-order usage, partial tool-call arguments, tool-message continuation, cancellation, 429/5xx, repeated model IDs across endpoints, credential redaction, and capability discrepancies. Live probes must be opt-in because they can cost money.
## 7. CLI-first, required TUI after core

### 7.1. Delivery split and shared application API

**CLI now:** `thras chat` is line-oriented; `thras run` executes a task and prints streaming progress; `thras run --output jsonl` produces typed machine-readable events; `thras --non-interactive` refuses approval-gated operations instead of silently approving. Include `--verbose` and trace references rather than dumping raw tool output into terminal/model context.

**TUI later (required):** start after the M8 CLI reliability gate. Spike Bubble Tea or an equivalent Go terminal library on macOS. The primary view is a streaming transcript with a composer and compact status. Reviews and approvals appear in context; local slash commands open secondary views. Context/token usage, workflow/profile and ticket status, active child sessions, skills/MCP information, and bounded trace detail are available without a permanent dashboard. `/login` and `/logout` reuse the application’s ChatGPT account operations while idle; logout requires confirmation. See the [M9 working spec](../../../.scratch/m9-full-screen-tui/spec.md) for the interaction contract.

Both clients use the shared application session lifecycle, typed turn observer, approval callback, and cancellation context, as described in [ADR 0023](../../adr/0023-share-the-application-and-tool-broker-between-presentations.md). The TUI runs the turn independently of rendering and may coalesce transient deltas, but must preserve action decisions and terminal outcomes. It neither parses the journal nor introduces an event bus. Read-only views use bounded application queries.

**M0 CLI contract:** `internal/app` opens or resumes the session and runs a turn with presentation and approval callbacks. JSONL approval requests expose a title, tool and call ID; decisions reference the approval event, and the formatted review stays on the terminal. Text mode escapes model terminal controls while preserving ordinary text and newlines. `chat` and `resume` reaching EOF without an instruction return a `session.idle` status with the actual session ID, without creating a turn or calling the model. Setup and persistence errors are `cli.error` records with a phase, not fabricated task events. With JSON, line-mode output is an array; an idle status is its sole entry. These status records are not persisted task events.

### 7.2. TUI acceptance gate

Verify the gate internally on the intended macOS build, without external participants. Complete a real coding task through the TUI, review its diff, and verify its result. Exercise refusal with no workspace effect, stop during active work, and recovery after an applied action without replay. Record observable workspace outcomes; external developer usability feedback belongs to M8.5.

- Running a task from CLI and TUI produces the same agent decisions, tool authorization, session format and Code Mode trace for identical inputs/config.
- A user can approve/deny the same tool call from CLI or TUI without duplicate execution.
- TUI can attach to an existing session, follow streaming events, recover after terminal resize/interruption, and show a bounded trace/diff without loading huge raw logs in memory.
- CLI remains usable in CI, SSH, pipes, inaccessible terminals and scripts even after TUI ships. `thras run --output jsonl` remains stable; TUI is an additional presentation layer, not the default execution dependency.

### 7.3. M9 session auto-write

Per-edit approval remains the default. [ADR 0024](../../adr/0024-scope-session-auto-write-to-direct-edits.md) adds a planned opt-in for new sessions, applied by the shared Tool Broker on behalf of either presentation. It waives individual prompts only for otherwise-allowed direct edits by the main agent; completed changes are still recorded and reviewable. File scope, stale-edit checks, writer leases, checkpoints, and unknown-outcome handling are unchanged. Resume does not inherit the opt-in. Nested and child edits, restore, command execution, and Git proposals retain their existing policy. The default-mode task in §7.2 still requires a diff review before approval.

### 7.4. TUI startup and saved default routes

**Status: M9.1 follow-up; ticket 08 behavior approved, verification pending.** [Ticket 08](../../../.scratch/tui-startup-onboarding/issues/08-release-setup-route-input-unresponsive.md) · [Working specification](../../../.scratch/tui-startup-onboarding/spec.md) · [SR-11](srs.md#sr-11) · [M9.1 acceptance](ats.md#m91--tui-startup-and-saved-default-routes) · [ADR 0025](../../adr/0025-separate-tui-setup-defaults-from-session-authority.md).

**START-01 — Entry and selection.** Zero-argument `thras` opens the same fresh-session TUI flow as `thras tui`; other root flags/subcommands and help retain their contracts. Both require terminal stdin/stdout; without a TTY return a nonzero result and line-oriented CLI guidance without session/browser/provider effects. Select a valid explicit invocation route first, otherwise an explicitly saved default model route. Ambient API credentials and an implicit model alone do not count as saved TUI consent; existing line-oriented implicit-default behavior is unchanged. Never auto-resume the latest session. Explicit route flags are invocation-only and never rewrite a default. Competing defaults block implicit selection only; explicit custom selection and custom setup can still use the trusted routes to repair the defaults.

**START-02 — Pre-session setup and readiness.** With no saved default model route or with an unusable saved default, show connection setup before shared session open. Disable composer submission and do not create a session journal, turn, writer lease or managed worktree. An invalid explicit invocation route produces an explicit error, not silent fallback. A locally ready saved or invocation route opens only the exact assessed provider, endpoint, account and model; refuse a changed selection before creating a session.

- With no saved default, suggest a connection for the setup draft using bounded, non-secret local metadata. Prefer the remembered, locally usable active ChatGPT account; otherwise prefer the configured OpenAI API route if its key is available; otherwise suggest a custom endpoint only if exactly one trusted, configured endpoint has usable local prerequisites. A suggestion skips route/account prompts and opens model selection, without choosing a model, saving a default or opening a session. Esc from model selection opens the route menu.
- If multiple custom endpoints are locally usable and neither higher preference applies, if no connection is ready, or if the saved default is broken, open the route menu. Do not apply the suggestion order to a broken saved default or silently switch its provider. The menu shows ChatGPT, OpenAI API and each configured trusted custom endpoint as individual entries; Up/Down moves the visible selection and Enter activates it.
- Setup performs no unsolicited browser launch, remote probe or inference; local assessment performs no provider requests. Exception: entering signed-in ChatGPT model selection automatically loads its account-scoped live catalog, including after a remembered-connection suggestion or successful explicit login. Show a visible Up/Down/Enter picker with loading and Retry/Back for empty/error, not manual Model ID entry. API-key/custom entry is unchanged. Local readiness and catalog listing do not prove remote authentication or tool compatibility. See [PRD-0002](../0002-chatgpt-model-picker/prd.md), [MC acceptance](../0002-chatgpt-model-picker/ats.md) and [ADR 0026](../../adr/0026-load-chatgpt-catalog-on-model-selection.md). This follow-up is specified, not implemented.

**START-03 — Provider-specific remembered access.** If the active ChatGPT account has no remembered usable connection, its route menu entry is labeled as browser sign-in. Enter on that entry explicitly launches the existing ChatGPT login flow; merely showing or highlighting it does not. Initial sign-in establishes the first active account; success advances directly to model selection without another route/account confirmation. ChatGPT keeps its private credential lifecycle; reuse the active registration until logout, revocation or unrenewable authorization requires explicit repair, without account rotation. API/custom credentials remain environment-derived, with variable/reference guidance but no secret input/storage in the TUI or route configuration. Custom endpoints must already be trusted/configured; setup does not provision destinations. Login success alone changes neither default nor session pin. Cancel/error returns to setup retaining non-secret draft selections. Successful login remains saved even if setup is abandoned. Keep account work pending through cancellation drain and join on exit; suppress raw OAuth/provider diagnostics that could contain secrets.

**START-04 — Complete and save.** After selecting a model, the developer must explicitly activate Complete setup. It requires a complete endpoint/provider-account/model choice, local credential prerequisites and a successful durable default save before session open. Use one shared application read/assess/save contract for the existing trusted user configuration; do not write configuration from presentation. Preserve other settings, aliases, routes and accounts; create missing configuration safely. Save a non-secret route representation resolvable by both TUI and CLI for ChatGPT, direct API-key and existing custom routes; no secret value is serialized. Bind the intended account at completion. Later sign-ins do not rewrite the saved default; a later active-account mismatch requires explicit repair rather than silently substituting that account. Existing valid defaults remain readable without destructive migration. Do not repurpose an unrelated existing alias to point at the new choice.

Writes must validate ownership, permissions, ancestors and file identity/types, reject malformed/oversize/untrusted data, and publish atomically/durably. Serialize cooperating Thras saves and detect existing-file changes through the final expected-version check. Atomic replacement is not compare-and-swap: only writers ignoring the lock can race between that check and rename. Missing-file publication atomically refuses to replace a competing creation. Preserve unrelated/unknown settings or refuse when preservation cannot be guaranteed. A detected conflict requires explicit reload/reselection, not silent overwrite or retry. No success message or session creation on save failure. A successful save followed by failed session open remains saved; report the distinct open failure, not chat-ready or an implicit rollback/retry. Disable duplicate submission during save/open/account work.

**START-05 — Later default and session actions.** After explicitly selecting ChatGPT in `/provider`, use the same account-scoped automatic catalog picker specified in [PRD-0002](../0002-chatgpt-model-picker/prd.md); merely opening the view or highlighting a route does not fetch. Cancellation and stale account/result handling preserve the current session. API-key/custom model entry remains unchanged. `/provider` exposes distinct Open new session and Save as default actions. Opening does not persist defaults; saving neither opens a new session nor repins the current one. Both are idle-only and exclude pending turn, account, save, session-transition or authorization work. Invocation flags do not save; intentionally saved defaults participate in ordinary shared non-overridden CLI resolution. A later save failure preserves the current session. If the final directory sync fails after publication, restore the prior logical binding under the configuration lock only if the publication is still ours. If rollback or its sync cannot be confirmed, report the configuration outcome as unknown and require inspection/reselection. Credential persistence, a default model route and session-pinned identity are separate contracts.

**START-06 — Resume, errors and authority.** Resume always follows the existing pin/lease/recovery path; changing defaults does not change a saved session. Invalid/mismatched/unavailable routes or busy ownership are refused without replacement session, inference, replay or gate resolution. Requested-turn remote rejection does not trigger browser login, probe, route/account/model rotation or automatic prompt resubmission. Show safe failure information and require explicit repair/retry. Setup/default/login actions do not infer or persist auto-write, edit/command consent, nested/child/restore approval or Git authority; explicit fresh-invocation grants retain existing scope and never transfer to a different session. Git-backed restrictions remain unchanged.

These behaviors are a post-alpha follow-up, not a retroactive change to M9 evidence, its waiver or pilot-entry/live-authorization rules. Deterministic tests require no real account activity or paid inference.

## 8. Main agent loop

### State machine

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle --> BuildContext: user prompt
  BuildContext --> Compacting: context threshold
  Compacting --> BuildContext: compact success
  Compacting --> Failed: cannot recover headroom
  BuildContext --> ModelStreaming
  ModelStreaming --> ToolDispatch: tool calls
  ModelStreaming --> Complete: final assistant response
  ToolDispatch --> AwaitingApproval: gated action
  AwaitingApproval --> ToolDispatch: approved
  AwaitingApproval --> BuildContext: denied result
  ToolDispatch --> ToolExecuting: allowed
  ToolExecuting --> AppendResults
  AppendResults --> BuildContext
  ModelStreaming --> RetryWait: transient provider failure
  RetryWait --> ModelStreaming: within retry budget
  RetryWait --> Failed: exhausted
  ToolExecuting --> Failed: unrecoverable failure
  Complete --> Idle
  Failed --> Idle
```

### Loop rules

1. Persist user input and stable session state.
2. Resolve trusted project/user preferences and select an execution profile with an explainable decision; build context from system prefix, task instructions, scoped preferences, project instructions, active skills, compacted history, recent turns, and limited tool results.
3. Check the model-specific input budget before each request; compact only at a **compaction boundary**, when no tool call is awaiting an outcome. The boundary may be within a turn.
4. Select the resolved provider and model alias; stream remote provider response through its adapter, reconstruct complete tool calls with stable IDs and opaque provider continuation metadata, validate arguments.
5. Dispatch tool calls via the same broker; persist individual spans and stable event IDs.
6. Turn tool failure into a structured observation where safe, rather than silently retrying mutating commands; translate the structured result into the chosen provider's tool-result wire envelope on the next model request.
7. Reconstruct context and continue until model stops, user cancels, max turns reached, deadline expires, or repair budget exhausted. A delegated child may run the **same loop** with a fresh session, scoped role, smaller limits and no implicit authority to spawn additional children.
8. End with final answer that distinguishes actions attempted, successfully executed, verified and unverified.

### Budgets and stuck detection

- `max_model_turns`, `max_tool_calls`, `max_elapsed`, `max_tokens`, `max_cost` (when provider cost known).
- Track repeated identical commands and repeated unchanged file content/diff fingerprints.
- On repeated no-progress, give model one structured warning, then stop or ask user.
- Cancel an in-flight call with `context.Context`; do not automatically replay side-effecting operations.
- Tool-call batches default to sequential; permit parallel **read-only** operations only after policy/independence checks. Delegation B permits multiple read-only children under bounded concurrency, but **never two writers holding the same workspace lease**.
## 9. Context management and compaction

### Segments

| Segment | Priority | Mutability |
|---|---|---|
| System/safety + tool protocol | Highest | Stable/cached |
| User instruction + AGENTS.md scope | High | Stable per project/snapshot |
| Approved, scoped personal preferences | High (bounded) | Stable per task/profile; loaded selectively |
| Active skill body (if activated) | High | On-demand |
| Current user task and explicit requirements | High | Immutable source event |
| Compaction summary | Medium-high | Replaceable, versioned |
| Recent conversation tail | Medium-high | Retained verbatim |
| Code search/file snippets | Medium | Just-in-time, cite files/line ranges |
| Old large tool output | Low | Artifact/trace reference, not repeated |

### Token budget rule

M3 takes context and output limits for the exact model route from the trusted `~/.config/thras/config.yaml`, not workspace config or catalog guesses. Resolve them once per invocation. Corrected limits apply on a later resume of the same pinned route without selecting a different route. Record the limits and their source with the context decision.

Given model context `W`, reserve output headroom `R` and estimate only adapter overhead `B` not already counted in the input:

`usable_input = W - R - B`

Estimate one token per byte of the redacted model input, including instructions, history, and tool schemas and results once. This is not a provider tokenizer; report estimates separately from any provider-reported usage. With no configured limits, apply a **64 KiB local input ceiling** instead of claiming a provider window.

Trigger auto-compaction at a configurable fraction of the applicable input limit (default **75%**). The trigger is not a hard cutoff: if compaction finds no useful improvement and the original request fits the hard limit, continue with the original view.

### Compaction algorithm v1

1. Identify the compaction boundary from the durable conversation. The original journal remains the full record; no transcript copy is required.
2. Select the oldest completed assistant exchanges, including fully resolved tool-call groups within the current turn. Preserve all user messages verbatim and in order as recorded after normal credential redaction. Retain the last two completed assistant exchanges and never split a tool-call group. Roll up a previous summary only when newly eligible history is included.
3. Before each attempt, durably record its start at this boundary. There are at most **two attempts per boundary**, across automatic and manual compaction or process restart. A fresh instruction creates a new boundary; a compaction event does not.
4. Use the pinned route for a bounded, tool-free request summarizing the selected history. Require the summarization input to fit without recursive compaction. Validate the structure and source references locally, and derive file changes and test outcomes from recorded events rather than model claims.
5. Accept a replacement only if it fits the hard limit and either brings the estimate from above to at or below the compaction trigger (75% by default) or reduces estimated input by at least 10%. Before a second attempt, replace eligible verbose tool results with stable references and reduce only safely discardable content. Do not submit identical summarization input twice.
6. Activate a validated, useful summary and its source coverage together in one durable journal record. The summary is historical context, never system instructions. Replace only the covered exchanges in the **model context view** and retain the original records and traces. An interrupted attempt cannot activate a partial summary. See [ADR-0010](../../adr/0010-journal-compaction-attempts-and-checkpoints.md).
7. If the protected content alone cannot fit, or neither the original nor compacted request fits, stop with `CONTEXT_BUDGET_EXHAUSTED` and actionable guidance. Do not drop user instructions to make room. A fresh session handoff is allowed only at a completed work-unit boundary. Never recurse into an unbounded compact/retry loop.

### Example persisted compact summary

```yaml
schema: thras.compaction/v1
objective: 'Fix intermittent timeout in parser tests'
constraints:
  - 'Do not change exported API'
decisions:
  - 'Use context cancellation, not a global timer'
changed_files:
  - 'parser/client.go'
test_status:
  - command: 'go test ./parser/...'
    status: failed
    trace: 'span-0018'
open_questions:
  - 'Check race under -race'
next_action: 'Inspect test failure at trace span-0018'
source_events: ['event-0007', 'event-0011', 'event-0022']
```

**Prompt cache:** keep the static prefix (system + stable tools/instructions) stable, append dynamic content after it, and measure provider cache hits. Preference selection should produce a stable bounded block for a task; do not churn the prefix with unapproved or irrelevant observations. Compaction strategy should minimize unnecessary changes to the prefix. Never treat the summary as a verified substitute for the underlying history.

**M3 context commands:** `thras context --explain SESSION_ID` displays budget, sources, summary versions and the largest contributors using local data only. `thras compact SESSION_ID` explicitly requests compaction with the same boundary, budget and attempt checks; it may call the pinned provider but does not start a new coding turn. The context explanation can include skill bodies, preference IDs and workflow profiles as later milestones add them.

### Context exhaustion receipt

An explicit provider context-window rejection stops the turn with `CONTEXT_BUDGET_EXHAUSTED` without replaying the request. Quota, authentication, and other unrelated failures keep their own classification. For either local exhaustion or a provider context rejection, report the estimated input size, applicable limit and source, attempt count, and an actionable next step. Persist the receipt when the journal is writable.

### Historical evidence lookup

One read-only broker tool accepts a stable reference and offset for a specific retained tool result or trace in the current session. Reject foreign references. Return at most **4 KiB per encoded result**, including metadata, with a continuation offset when more retained evidence exists. Return recorded outcomes, not opaque provider data, approval prompts, saved script source, or whole journals. Lookup does not increase capture limits or run an operation to reconstruct discarded output.

## 10. Code Mode: required detailed design

### Core semantics

- When macOS worker isolation is verified, `run`, `chat`, and `resume` automatically offer the model a `code` tool; no opt-in flag is required. It accepts new JavaScript source or a saved script reference from the same session. Save new source atomically before execution. An explicit request to reuse a script is a fresh run and does not reuse old approvals.
- Source runs as a function body in a JS interpreter embedded in a **separate worker process written in Go**, invoked as `thras codemode-worker`.
- The worker has **no Node.js, require/import, direct filesystem, shell, network, environment or host process API**.
- M2 scripts can read and request edits to existing workspace files through the existing Tool Broker, or read a bounded completed project-check log from their own session. They can access `trace.id` and emit `text(...)` or `return` a result. File creation, search, shell and check execution are not available to scripts in M2.
- Every nested call is validated and authorized independently. Each edit requires its own approval. The per-script limits are 25 dispatched nested calls, 8 KiB of model-facing result, and 60 seconds including any approval wait. The first over-budget request is recorded as denied without dispatch. If the deadline expires or the worker exits while awaiting approval, do not apply that edit. Uninterruptible host storage I/O can delay the final receipt.
- Only the bounded summary and receipt go to the model. The CLI reports the trace ID and provides one local command to inspect the source, each call, and its recorded outcome. Model-driven lookup of historical traces is deferred to M3.
- M2 leaves completed edits in place on script failure. The trace records each completed outcome and marks any start without a result as unknown. Resume does not automatically replay the script or its nested calls. M4 adds workspace checkpoints and conflict-aware restoration; neither milestone promises all-or-nothing rollback.

### M2 project checks and logs

- On a new session, discover existing `test`, `build`, and `lint` scripts from the workspace root's `package.json` for npm projects. Discovery reads configuration only: it runs nothing and writes nothing into the repository. Other package managers and monorepo discovery are deferred to M4. The existing manual `THRAS_PROJECT_CHECK` remains supported.
- Store each discovered name, exact command and script definition in the session. To run one, the agent requests the check by name through the direct Tool Broker. Review shows the command and definition; each run requires fresh approval in a trusted disposable workspace. Execute the pinned body using `/bin/sh -c` with a PATH that includes `node_modules/.bin`, not `npm run` (which would reread mutable configuration after approval). M2 does not run implicit npm pre/post hooks, use `.npmrc`, populate npm lifecycle variables, or install dependencies. The agent cannot supply arbitrary commands and a script cannot request check execution.
- Resume keeps the saved commands without rediscovery. Refuse a check whose saved definition no longer matches the project and direct the developer to start a new session to rediscover it. Never rerun a check on resume.
- A completed check returns its exit status when available, a run ID, and bounded output. A script can retrieve that bounded log only by run ID from the same session, including after resume. Missing, incomplete, or other-session records are refused. Reading a log never starts or replays a process.

### JS interpreter choice

Use **`github.com/dop251/goja` as a candidate** because it is pure Go, supports JavaScript execution and interrupt hooks. Do not treat it as an OS sandbox. Keep the interpreter behind a small internal adapter to replace it if memory/async behavior is unsuitable. Host broker calls in M2 are **synchronous from the script's perspective**, so the example above does not use `await`. Top-level `return` works because the host wraps source inside a function. For parallel read-only operations, consider `tools.parallel([...])` in a later milestone; full `async/await`/`Promise.all` parity is a separate deliberate engineering task, not implied by the first prototype.

### macOS security rule for Code Mode

**Goja interprets JavaScript; it is not a sandbox.** The macOS cgo worker installs a deny-default Seatbelt profile before opening the guest protocol. It verifies filesystem, network, and process denials and completes a challenge over private inherited pipes before receiving source. It runs without credentials or a hard heap quota; wall time and IPC are bounded. If isolation is unavailable or fails verification, explain why and keep Code Mode disabled for the rest of the invocation without override, even if it was previously offered. Direct tools retain their current trust rules; a new invocation can verify again. The broker still checks workspace paths and edit preconditions.

M2 does not provide shell or privileged Git execution; the broker rejects those requests and excludes Git metadata from workspace tools. Future shell support requires separate process isolation and the existing Git approval gates. Command-string matching alone cannot enforce that boundary. See [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md).

### Worker protocol

After the startup challenge, use size-bounded length-prefixed JSON frames over two inherited pipes; stdio is disconnected from the terminal. The source is data, not a filesystem capability:

```json
{"type":"script.run","trace_id":"<session-id>:7","source":"return tools.read({path:'pagination.cjs'});"}
{"type":"tool.invoke","id":1,"tool":"read_file","args":{"path":"pagination.cjs"}}
{"type":"tool.result","id":1,"result":{"content":"…"}}
{"type":"script.done","summary":"…"}
```

`tools.invoke(name, args)` submits a request to the same allowlist as the named helpers; unsupported tools are denied and traced. The worker cannot call unrestricted host functions. The broker maps each invocation to the current task identity, permissions, scope, and trace span.

### Trace layout

M2 uses the owner-only `session.jsonl` journal. A `code.saved` event durably stores exact source before execution. `code.run` refers to that event and its ID is the trace ID. Linked `code.*` events retain nested calls, approvals and results without entering the model's conversation history. `thras trace show TRACE_ID` reads the valid prefix of this journal; a torn final record prevents resume but does not prevent inspection of earlier events. Redaction is best effort and does not make traces safe to share publicly.

### Exact result contract

```json
{
  "content":"Inspected two files and applied the approved fix.",
  "code":{
    "status":"completed",
    "script_id":"<session-id>:6",
    "trace_id":"<session-id>:7",
    "completed_edits":[3]
  }
}
```

If the serialized model-facing result exceeds the limit, cut the summary and set `truncated`. On failure, the receipt includes a status and the numbered completed edits and unknown calls when present. The local trace retains per-call records subject to storage and privacy limits. Bounded model lookup of historical traces belongs to M3; M2 permits only the same-session check-log lookup described above.

### Failure/abuse cases

| Case | Required behavior |
|---|---|
| Endless JS loop | Parent kills worker on deadline; marks partial trace |
| Tool call over count budget | Broker rejects; no further side effects |
| Shell or project-check request from script | Broker denies and traces the request without starting a process |
| Script crash after edit | Edit persists; do not replay; user sees completed and unknown outcomes |
| Large aggregate result | Model receives a bounded summary; call outcomes remain inspectable |
| JS tries `require`, `fetch`, process/env | Not exposed to M2 scripts |
| Check log from another session, or no completed run | Refuse lookup without starting a process |
| Worker crashes | Host remains alive and records failed call |
| JS starts hundreds of operations | Cap tool count, concurrency, bytes and wall time |

## 11. Built-in tools and extensibility

The planned core catalog below is not the M2 tool surface. In M2 the existing direct tools remain alongside Code Mode when isolation is verified; shell is unavailable.

1. `read` — bounded file reads with byte/line ranges.
2. `edit` — exact text replace, precondition and atomic write.
3. `write` — create/overwrite with explicit overwrite rules.
4. `shell` — cwd, deadline, stdout/stderr capture, permissions.
5. `code` — saved JS program calling the tool broker.

`grep`, `glob`, `git.status`, `git.diff`, `lsp.definition`, `lsp.references`, `lsp.symbols`, `lsp.diagnostics`, `todo` may be available as **deferred/discoverable tools**, especially inside Code Mode, without bloating the model-visible schema. If a task needs only one call, direct tools avoid a script overhead.

### M8 bounded directory discovery

The Tool Broker offers `list_directory` only as a direct read-only tool in ordinary parent coding sessions, in Git-backed and plain workspaces. A required path of `.` selects the root; other paths must name a clean workspace-relative directory. Return only immediate workspace-relative paths and entry kinds. Exclude hidden entries and hidden-directory traversal, Git metadata and aliases, links, special files, unsafe names and paths with known credential values. Scan up to 256 entries plus one overflow check, return at most 8 KiB, and mark results truncated when a cap omits entries. A valid missing-file read points to discovery without relaxing file-read validation.

Listing requires no approval and grants no additional authority. Refuse requests from Code Mode, child sessions and pinned reviews even when the tool is named explicitly. Existing edit, check and Git approval rules are unchanged. See [ADR-0016](../../adr/0016-limit-brokered-directory-discovery.md) and [M8-AC-01](ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization).

### Tool registry

Each tool declares `name`, `description`, `inputSchema`, `capabilities`, `risk`, `outputShape`, `exposure`, `timeout`, and `version`. Nested tools can be filtered by scope and trust. Tool namespaces should be discoverable on demand (`tools.search`/`tools.describe`) without injecting every MCP schema into each model prompt.

### Skills/instructions

- Use portable `SKILL.md` with YAML metadata. Discover metadata first, load body only when selected/required, and read bundled references as needed.
- In M5, load optional global `AGENTS.md` from the user-owned Thrasymedes config directory and optional project `AGENTS.md` from the selected workspace root. Repository content cannot select the global file. Starting in a subdirectory does not change the project source; do not walk above the root or load nested guidance. Nested/path-scoped `AGENTS.md` is deferred to a later milestone.
- Instruction order: built-in safety/system > explicit user config and global `AGENTS.md` > workspace-root `AGENTS.md` > task-level instructions. Global guidance wins conflicts with project guidance; show sources, scopes and conflicts in `thras resources explain` under a versioned precedence rule. Local checks compare keyed declarations and literal negations; explain that free-form prose is unchecked and do not call the model for conflict detection. Neither file grants tool permissions.
- In M5, the selected workspace’s `.agents/skills/` is the only skill source. No external paths, compatibility imports, or symlink escapes; report duplicate skill names instead of choosing silently.
- Project-provided scripts/skills are untrusted content until approved. Reading a skill does not grant permission to run its scripts.

### MCP

Use the **official `github.com/modelcontextprotocol/go-sdk`**. Handle stdio and HTTP transports according to supported SDK versions. Apply schema validation, namespace exposure, approval and trace handling to MCP tools. Server configuration, start/connect authorization, and tool authority are distinct. Use an explicitly user-authorized first install/load to discover the inventory, then ask once to approve the displayed server configuration and tool inventory. Persist that grant across sessions; the broker checks each call without prompting for unchanged, covered tools. Changed server command or URL needs a new grant; new or changed tool definitions are blocked pending approval while unchanged tools continue. See [ADR-0012](../../adr/0012-pin-mcp-approval-to-reviewed-tools.md).

### Hooks

Define typed Go callbacks: `OnSessionStart`, `BeforeModelRequest`, `BeforeTool`, `AfterTool`, `BeforeCompaction`, `AfterCompaction`, `OnSessionEnd`. M5 hooks are observational only: callback failures cannot authorize or replay an action. No arbitrary project-local plugin loading.
## 12. Persistence, resume and safety

### Session event example

This excerpt omits intermediate exchanges, including the retained recent tail.

```json
{"seq":1,"type":"user.message","id":"evt-1","data":{"text":"fix parser test"}}
{"seq":2,"type":"model.response","id":"evt-2","data":{"tool":"code","script":"step-0008"}}
{"seq":3,"type":"tool.started","id":"evt-3","parent":"evt-2","data":{"trace":"run-0fc9"}}
{"seq":4,"type":"tool.completed","id":"evt-4","parent":"evt-3","data":{"status":"ok"}}
{"seq":12,"type":"context.compaction.started","id":"evt-12","data":{"boundary":"evt-11","attempt":1}}
{"seq":13,"type":"context.compacted","id":"evt-13","parent":"evt-12","data":{"covered_groups":["evt-2"],"summary":{"objective":"fix parser test"}}}
```

- Append-only JSONL is canonical in MVP; retain sequence, schema version, correlation/parent IDs.
- Atomic checkpoints/snapshots may accelerate load but must be derived from event history.
- **M0 resume:** Reopen private JSONL from the original workspace with the original route, credential and configured project check. The header stores a fingerprint of the configured high-entropy API key, not the key; replacing credentials or opening an older unbound log requires a new session. A mismatch stops before any model request or append. Restore recorded conversation and outcomes as context: if any part of a model tool-call group cannot be restored, present the entire group's outcomes as historical text instead of sending partial tool protocol items or opaque reasoning.
- **M0 interruption:** A recorded start without a result is an unknown outcome, not success, failure or rollback. The developer inspects the workspace and gives a fresh instruction. Any new edit or project check needs fresh approval; neither recorded actions nor approvals are replayed. M0 does not discover surviving processes, reconcile unknown effects, or reattach to a tool in progress.
- **M3 resume:** Reopen the same session with its last valid compacted model view and recorded history. Report starts without results as unknown; require a fresh instruction before inference. Do not replay any recorded action or approval, or reattach to a process. If the final journal record is partial, refuse ordinary resume with an explanation. Leave the original intact and permit local inspection of earlier traces in the valid prefix.
- **M3 handoff:** After a completed turn, the developer explicitly marks a work unit ready with `thras handoff save`, supplying decisions and next work and optionally selecting recorded check receipts. Store the immutable handoff and evidence references in the source journal. Distinguish no check recorded from a start with an unknown outcome. `thras handoff show HANDOFF_ID` inspects it locally. `thras run --handoff HANDOFF_ID` starts a fresh session in the same workspace on the same model route, not the current default. Imported results are historical and do not establish what passes on the current files. A handoff copies neither the conversation nor tool approvals; new edits and checks require fresh approval. Automatic ticket scheduling is deferred to M6.
- **Later recovery:** Managed recovery may recheck whether a process is alive, whether a command already completed, and current file contents. **Never replay write/shell/MCP calls automatically**.
- Provide `/undo` through Git diff/checkpoint only after checking uncommitted user changes; not required in initial prototype.
- Workspace mode is **Hybrid**. Routine coding defaults to direct working tree with a baseline snapshot and mutation journal; multi-ticket, controlled-risk and parallel-writer tasks prefer managed isolated worktrees. Explicit `--workspace direct|worktree` may override soft routing within security policy. A worktree does not automatically inherit uncommitted user changes, dependency installations or secrets; it is not an OS sandbox.
- Agent-only diff is computed against a **captured baseline** rather than `git diff HEAD` alone. Restore must compare current content hashes; if user/process changes intervened, preserve those changes and report conflict. Never use destructive `git reset --hard` by default.
- Approval requests and decisions are durable; M0 only waits within the current invocation and does not restore pending gates. Later managed gates may support resumed wait states with deadline/expiry/revalidation semantics. Non-interactive CLI persists an approval request and exits with a documented status rather than hanging or silently approving.
## 13. Personalization & adaptive workflow (required product capabilities)

**Decision:** Keep both from RFC-0001 v0.1–v0.3, but integrate them into the simpler general-purpose harness rather than building a second orchestration platform. The agent loop is still one loop. `preferences/` contributes bounded guidance; `workflow/` chooses budgets/checks/approval posture; `feedback/` records evidence for future improvements. The agent does not control these modules through prompt text.

### 13.1 Personalization: three independently managed layers

| Layer | Source | Interpretation | Enforcement |
|---|---|---|---|
| Explicit user preferences | `~/.config/thras/preferences.yaml` | Developer style (e.g., minimal abstractions, response verbosity, preferred test strategy) | Bounded instruction block and optional predefined checks |
| Project conventions | `.thras/preferences.yaml`, trusted `AGENTS.md` | Repository-specific patterns and conventions | Project-scoped guidance, existing tool/policy checks |
| Task overrides | CLI flags and current user request | Requirements for this task; do not mutate permanent settings | Explicit overrides for soft stylistic rules only |

Safety rules are **not preferences**. The separate `policy/` module controls filesystem/network/process permissions and is never weakened by a learned preference or task profile. Hard tool policy has precedence. For style, explicit task intent wins over global defaults unless it conflicts with a trusted hard constraint; unresolved conflicts must be explained to the user.

Schema example (illustrative):

```yaml
schema: thras.preferences/v1
preferences:
  - id: design.prefer-small-diffs
    scope: { repos: ["*"] }
    applies_to: [bugfix, refactor]
    text: "Prefer focused diffs; avoid unrelated restructuring"
    status: active
    provenance: explicit-user
  - id: testing.go-focused-first
    scope: { languages: [go] }
    text: "Run affected package tests before the full suite"
    status: active
    provenance: explicit-user
```

Resolution order: hard policy is evaluated independently; within stylistic instructions, choose active entries matching task, repo, language and path, remove duplicates, exclude genuinely conflicting applicable entries and explain the competing sources, cap injected tokens, and snapshot resolved IDs/hashes for the session. `thras prefs explain` lists **why** each current entry was included or excluded. `thras prefs explain --session SESSION_ID` reads the latest recorded turn’s bounded, redacted explanation and applied hashes from the original workspace. It does not read live preference files or contact a provider; sessions without a recorded explanation report that history is unavailable. Preference text from untrusted repo files is never allowed to reconfigure security policy.

<a id="adaptive-workflow"></a>

### 13.2 Adaptive Engineering Workflow: task phases + orthogonal safety/effort profiles

**Revision based on Matt Pocock's April 2026 AI Engineer workshop and July 2026 Skills walkthrough.** The adaptive part is not simply "how much should the agent think?" but **which engineering activities should this task perform and when should control return to a human?** Phases are *optional, composable and inspectable*, not a universal waterfall. Current upstream skill implementations may evolve independently of the videos.

#### Two orthogonal decisions

1. **Workflow path (task scope/ambiguity):** `direct`, `grill`, `code-investigation`, `prototype`, `spec`, `tickets`, `implement`, `review`, `qa`. A workflow is a graph of selected **coding/engineering** phases, not a new agent loop; a research phase, when configured, means **bounded codebase/API feasibility investigation for implementation**, never general autonomous research.
2. **Execution posture (risk/resources):** `focused`, `standard`, `controlled` adjust approvals, verification level, tool/time budgets and isolation. A direct task may still be controlled if it touches production secrets. A long, safe feature can use a multi-ticket workflow with standard posture.

| Task signals | Path (default proposal) | Notes |
|---|---|---|
| Simple, clear, low-risk edit | `direct → verify → review(optional)` | Do not demand PRD/grill/tickets |
| Ambiguous requirement or significant design choice | `grill → implement → verify → review` | Ask high-value questions, one at a time; allow explicit skip |
| Uncertain design/API feasibility | `code-investigation` or time-boxed `prototype → grill/spec` | Preserve findings; prototype artifacts are disposable unless explicitly promoted |
| Large feature crossing sessions/context budgets | `grill → spec → tickets → [implement(ticket) → review(ticket)]* → QA` | Use dependencies, vertical slices and fresh sessions per ticket |
| Dangerous migration / broad mechanical refactor | Scope analysis + explicit plan/approval; `expand–contract` when vertical slicing cannot remain green | Risk posture is `controlled`, even if steps are few |
| Existing ticket/clear spec | `implement(ticket) → verify → fresh review` | Never repeat questioning already resolved in artifacts |

#### Phase contracts

- **GRILL / ALIGN:** Explore relevant repository context and clarify behavior, constraints, trade-offs, out-of-scope and test seams. Persist explicit decisions to ADR/glossary if project conventions permit. End on user alignment (or consciously accepted uncertainty), not an arbitrary question count. Do not silently block a trivial fix with a long interview.
- **CODE-INVESTIGATION / PROTOTYPE:** Gather evidence, or run a reversible, clearly throwaway spike if design cannot be resolved by reasoning. Save a reference artifact and stop condition. No automatic promotion of prototype code.
- **SPEC:** Capture the desired observable destination, user stories, implementation decisions, test seams, out-of-scope and acceptance criteria. Use `to-spec`-style synthesis of already settled discussion; avoid speculative file-level steps that rot quickly. Only require a spec when it buys clarity across sessions.
- **TICKETS:** Split by **verifiable vertical slice** across layers, not frontend/backend/test departments; each ticket includes blockers, acceptance, context pointers, and a size estimate. Prefer one fresh context window per ticket. Wide mechanical refactors may require expand–contract instead.
- **IMPLEMENT:** Select next unblocked ticket; create a fresh work-unit context; run red→green at an agreed behavioral test seam where appropriate; invoke Code Mode for batched observations/actions; target quick tests during work and full checks at completion; write evidence + handoff.
- **REVIEW:** Fresh *read-only* session independent of implementation transcript. Keep separate `spec compliance` and `code/standards quality` axes. Deterministic checks run first; model review is advisory unless human confirms. In the earliest prototype, sequential fresh review is sufficient; at core completion, **lightweight read-only reviewer subagents** can run concurrently with other scoped read-only code inspections.
- **QA:** User-facing testing plan and explicit human inspection/acceptance for non-trivial changes. Failure creates new work or returns to a previous phase, never silently marks success.
- **RETRO:** Optional post-task analysis of trace and feedback: navigation bottlenecks, missing deterministic checks, overly verbose prompts, inefficient tools, standards for reviewer and candidate personal preferences. Never automatically change safety constraints.

#### Phase transition state machine

```mermaid
stateDiagram-v2
    [*] --> Intake
    Intake --> Direct: Clear and bounded
    Intake --> Align: Ambiguous / important unknowns
    Intake --> CodeInvestigation: Feasibility unknown
    CodeInvestigation --> Align: Findings available
    Research --> Prototype: Need empirical spike
    Prototype --> Align: Evidence available
    Align --> SingleUnit: Fits a fresh session
    Align --> Spec: Multiple sessions / dependencies
    Direct --> Implementing
    SingleUnit --> Implementing
    Spec --> Tickets
    Tickets --> Implementing: Ready ticket
    Implementing --> Verifying
    Verifying --> Implementing: Fix bounded failure
    Verifying --> FreshReview: Evidence ready
    FreshReview --> Implementing: Fix review findings
    FreshReview --> NextTicket: Ticket reviewed
    NextTicket --> Implementing: Ready ticket exists
    NextTicket --> HumanQA: All tickets complete
    FreshReview --> HumanQA: Single unit done
    HumanQA --> Accepted: Human accepts / read-only complete
    HumanQA --> Align: Requirements changed
    HumanQA --> Implementing: Rework required
    Accepted --> [*]
```

For trivial tasks, the system can auto-decline optional phases, and `HumanQA` may be a concise confirmation/receipt rather than a mandatory blocking screen. For destructive deployment, explicit human approval remains mandatory independently of phase selection.

#### Context discipline and fresh handoffs

- **One bounded work unit per fresh execution context when feasible.** The "smart zone" is a useful empirical hypothesis, **not** a universal 100k/140k threshold. Use provider-model capabilities, budget and observed quality; benchmark rather than hardcode.
- Prefer **handoff + clear context** at a completed ticket boundary. Handoff carries `specRef`, `ticketRef`, repository commit, tested interfaces, unresolved decisions, evidence refs and next-ticket dependency IDs. Keep complete original session and Code Mode traces on disk.
- Retain auto/manual **compaction within a unit** when approaching usable context budget. Do not compact an unresolved tool call/result pair, and never let compaction overwrite durable ticket or decision state.
- A reviewer receives `baseCommit`, pinned diff, spec pointer, project standards and verification receipts **but not** the implementer's full reasoning transcript. That independence is intentional; review reports both quality axes without merging them into a single score.
- The default implementation context contains concise task instructions, code pointers and relevant preferences. Detailed coding standards and historical feedback should mostly be pulled during review, minimizing implementer context pressure.

#### Scheduler and explainability

`workflow/selector` emits a `WorkflowPlan` snapshot: list of phase nodes, prerequisites, rationale, risk posture, budgets and user overrides. `workflow/runner` dispatches phases through the same Go agent loop, saves state after each phase, and stops at human gates. `workflow/tickets` maintains a local dependency graph. M6 runs one ready ticket at a time with a fresh implementation session and a separate read-only review. In a Git-backed multi-ticket workflow, if an edited ticket passes review but is not yet committed, pause before admitting another writer. The developer can pause or stop without committing; a read-only ticket or a plain-directory workflow has no Git commit gate. M7 adds opt-in delegation to one-shot CLI tasks without automatically adding children to the M6 workflow. Target C later enables multiple writing ticket agents in separate worktrees.

Suggested CLI:

```sh
thras run "Add payment reconciliation"  # adaptive workflow is implicit
thras run --workflow direct "Fix typo in README"
thras workflow explain
thras workflow plan
thras workflow next
thras workflow resume <workflow-id>
thras workflow review --from <base-ref>
thras workflow qa
thras workflow retro
```

Example persisted decision:

```json
{
  "schema": "thras.workflow-decision/v1",
  "selected_path": ["grill", "spec", "tickets", "implement", "review", "qa"],
  "posture": "standard",
  "reasons": ["requirements ambiguous", "likely multi-session feature"],
  "user_override": null,
  "selection_version": "pocock-inspired-rules/v1",
  "next_gate": "await-user-alignment"
}
```

Adaptive routing is the engine default and does not make an extra model request. It uses deterministic task signals and active structured workflow choices from the resolved M5 preference snapshot, not prose interpreted as engine instructions. Clearly small requests stay direct; an unclassified request without a reason to block starts as a single work unit. Record the selected phases, independent execution posture, reasons, and matched preference inputs for local explanation after resume or compaction. `--workflow direct` is a soft phase override and cannot suppress required safety gates or lower enforced posture. A later model-assisted suggestion may be non-authoritative only.

**Reuse without duplication:** The implementation of interview questions, spec text structure, TDD guidance, code-review rubrics and retrospectives can be loaded from compatible Agent Skills (including `mattpocock/skills` with appropriate installation/version controls). Thrasymedes owns the lifecycle, phase selection, DAG, session boundaries, trace, access policy and evidence. Do not fork those skill contents into the Go source code. The official skills repository is MIT licensed as of the checked revision; record license/version/provenance for installed assets.

### 13.3 Feedback: learning without unreviewed self-modification

Feedback is a **first-class event** even before automatic learning ships. Thrasymedes records explicit `accept`/`reject`/`rework` feedback, reason, task metadata, the reviewed diff fingerprint, model/provider and profile. It stores provenance and can propose candidate preferences, but **does not auto-activate them**.

Candidate lifecycle:

```mermaid
stateDiagram-v2
    [*] --> Observed
    Observed --> Proposed
    Proposed --> Evaluating
    Evaluating --> PendingApproval: No critical regression
    Evaluating --> Rejected: Regression or invalid scope
    PendingApproval --> Active: Developer explicitly approves
    PendingApproval --> Rejected: Declined
    Active --> Suspended: Regression or conflict
    Suspended --> Active: Re-evaluated and approved
    Active --> Revoked: User revokes
```

MVP requires **capture + inspect + explicit preference editing**. M5 owns preference editing, resolution and explanation; M6 consumes the resolved snapshot for workflow choices. Proposal generation and regression-driven activation arrive later, but their event IDs and provenance are accounted for in the session schema from the start. Feedback never changes MCP permissions, safety policies or the Code Mode broker.

### 13.4 Module and runtime boundaries

- `preferences/`: load/validate/scope/resolve; emits bounded, provenance-tagged `PreferenceSnapshot`. No permission changes or implicit self-updates.
- `workflow/selector`: pure task→phase-graph proposal with reasons and `focused|standard|controlled` safety/effort posture. No provider API dependency in v1.
- `workflow/runner`: durable phase transitions, user gates, resumption, handoff emission and stopping conditions. **Does not own** the agent loop or provider clients.
- `workflow/tickets`: local dependency DAG, readiness checks, per-ticket evidence and stable IDs; external tracker integration optional.
- `resources/skills`: versioned skills resolver; phase-specific skill references and capability checks, on-demand activation. Does not assume vendor-specific skill commands exist.
- `session/` and `context/`: separate original transcript/evidence from model-visible view; fresh-session handoff for tickets/review; auto-compact within work unit.
- `feedback/`: explicit accept/reject/rework and retro candidates, with references to code diff, workflow path, costs and quality outcomes.
- `agent/`: one general Go loop, instantiated for implementation, fresh review or bounded child coding sessions with different tool permissions and prompt scopes. Review and code-inspection children are read-only; only one writer may hold a workspace lease.
- `tools/broker/`: always enforces hard tool policy, independently of model, workflow selector, reviewer or Code Mode script.
- `provider/`: explicit account/model route per session. Workflow selection is not allowed to bypass credential, quota or capability policies; reviewer may request a separate configured route only through normal Provider Management.
- `trace/`: records phase changes, parent/child session IDs, tool delegation scopes, selected skill versions, task/ticket context refs, compaction events, verification, review findings and approval source.

### 13.5 Testable product requirements

1. A style preference applies only when its repo/language/task scope matches.
2. A task override changes soft guidance without mutating global config or bypassing hard policy.
3. `thras prefs explain` identifies provenance and conflicts; `thras workflow explain` reports deterministic reasons.
4. A high-risk file discovered during work escalates the workflow before further sensitive changes.
5. Auto-compaction keeps active preferences and decisions, while dropping stale feedback chatter from model context.
6. Direct tools and nested Code Mode tools obey exactly the same permission floor across every profile.
7. Feedback capture is durable; unapproved candidate preferences are never loaded into model instructions.
8. An optional workflow study can measure the effect of adaptive selection on accepted tasks, user rework, cost, elapsed time and policy violations. Keep it separate from the [M8 diagnostic round](ats.md#215-experimental-protocol-repeatability-baseline-and-ablation). Neither a workflow study nor a delegation study is required for that round.
9. A trivial edit can complete without grill/spec/tickets; the workflow explains why phases were skipped.
10. A multi-session feature is divided into vertical slices with explicit blockers; no ticket starts before dependencies are resolved.
11. A fresh ticket/reviewer context has only required pointers and evidence, not previous agent reasoning transcripts.
12. Compaction within a ticket preserves ticket IDs and test state, and never replaces a durable handoff.
13. Spec and standards review report distinct findings; an unsupported model opinion never masquerades as a passing test.
14. User can override soft phase selection but not hard security approval.
15. An upstream skill can be installed/updated without editing Go workflow code; skill version is pinned per session.
16. No behavior depends on an unverified universal 100k/140k token threshold.
17. A child coding agent starts with an independent context/session and can never inherit broader rights than its parent.
18. Concurrent read-only child sessions do not mutate the workspace, Git metadata or provider credentials.
19. A delegated writer holds the workspace's exclusive writer lease for the full child run. No M7 child may delegate.
20. A future task-writer in a separate worktree can reuse the current session/handoff/broker interfaces without requiring changes to the core turn loop.
21. Fresh review summaries are supported by pinned source diffs/tests rather than assertions from the implementing agent.
## 14. macOS-first code intelligence, workspace, Git review and coding delegation (platform, workspace, Git and delegation decisions)

### 14.1 macOS + Node.js/TypeScript project intelligence

- Build/test macOS first. Thrasymedes itself remains a Go executable; Node.js may be used as a **project toolchain**, not as a required agent runtime.
- Discover `package.json`, lockfiles (`pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, `bun.lock`/`bun.lockb`), `tsconfig.json`, workspace packages, script names, test and lint/typecheck commands; do not implicitly install dependencies or run package lifecycle scripts.
- Implement a Go LSP client starting with `typescript-language-server` and the repository's TypeScript version when available; expose definition, references, hover, document/workspace symbols and diagnostics. The language server owns semantic symbol indexing initially. Do **not** build a separate persistent graph/vector index before measuring missed retrieval and performance on actual repos.
- `docs.fetch` is off by default. The Tool Broker enforces an explicit HTTPS host allowlist, blocks private/local destinations, rejects redirects and sends no credentials. Allow well-formed query selectors, refusing recognized credentials in raw or decoded URLs before any request. Cap the whole request at 10 seconds and the response at 1 MiB; apply a separate smaller model-visible text cap. Return source provenance and treat fetched text as untrusted evidence. No general-purpose browsing.
- M4 discovers npm and pnpm workspace members and recognizes the listed lockfiles. Discovery does not add executable package checks; the M2 check surface remains unchanged.
- `--enable-lsp` explicitly authorizes language-server and project-toolchain launch for the current `run`, `chat`, `resume`, or local `lsp` invocation. Resolve the installed server through trusted paths outside the checkout, launch without provider credentials, and use bounded, cancellable requests and results scoped to the selected workspace. The server may load project code; use only in a trusted workspace. Missing or disabled LSP does not prevent ordinary coding. The CLI and direct broker tools share the same operations and coordinate convention. M4 does not expose LSP in Code Mode.
- Sandbox capabilities must be probed on each supported macOS configuration; explain which restrictions are enforced. A local project running `npm`, `pnpm` or `bun` scripts requires policy enforcement at the process boundary.

### 14.2 Workspace selection ([ADR-0004](../../adr/0004-use-hybrid-workspaces.md))

| Signal | Preferred workspace | Note |
|---|---|---|
| Small/clear change in one session | `direct` | Capture complete baseline of affected files and Git index/staged state |
| Repository contains pre-existing user modifications | `direct` with conflict checks | Never assume `git diff HEAD` is agent-only |
| Multi-ticket feature, broad migration or controlled-risk change | `worktree` | Separate task branch; explicit dependency/environment setup |
| Target-C simultaneous writing tasks | one `worktree` per writer | Distinct branches and isolated file trees; not an OS sandbox |
| CLI explicit override | requested mode if policy permits | Never switch after edits without a reviewed migration/checkpoint |

In M4 mode selection is explicit: default to direct in the existing supported checkout or plain directory. `run` and `chat` accept `--workspace worktree` to start on a separate task branch from the current commit of a conventional Git repository. Persist and verify the selected checkout identity; resume and local session commands require that checkout, not the source checkout. No mode switching, checkout hooks, external filters, submodule setup, dependency installation, or copying unstaged, staged, untracked or ignored user contents. Exit retains the task branch and worktree. Automatic routing and integration are deferred. For commands with an optional `--session ID`, supply the owning ID to operate in a managed worktree.

Each authorized broker edit (including an approved nested Code Mode edit or an eligible [M9 auto-write](#73-m9-session-auto-write)) records exact bounded preimages and postimages, hashes, file modes, the affected path's staged baseline, and source event references in the private session journal. Record intent before publication. Require a durable completion to attribute a change; interruption of an edit or restore leaves the path unknown, even if the expected bytes are present, and never triggers replay. Keep raw checkpoints out of model context and evidence lookup. `thras diff --session ID` reviews recorded transitions, not current `git diff HEAD`; report ambiguous overlap and unknown outcomes separately. `thras git status` describes the live checkout. These local commands make no provider calls.

In direct mode, explicitly restore one newest unreverted checkpoint for its path only while the current postimage still matches; preserve intervening user changes, file modes, and the Git index. Serialize Thrasymedes mutations within a workspace and revalidate immediately before publishing; external editors need not cooperate. A Code Mode script is **not** a transaction. Test/build side effects and unknown changes are not included in the agent-only diff or automatically undone. See [ADR-0011](../../adr/0011-attribute-workspace-changes-to-completed-edits.md).

### 14.3 Review-gated Git operations ([ADR-0005](../../adr/0005-gate-git-actions-on-reviewed-proposals.md))

Git actions are separate authorities:

| Action | Default policy |
|---|---|
| `status`, `diff`, `log`, read-only inspection | Allowed |
| Managed checkpoint and task worktree creation | Allowed under workspace rules |
| Review code changes | Required CLI workflow for commit proposal |
| `commit` | **Explicit approval** bound to precise commit proposal |
| `push` | **Separate explicit approval**; no implicit push after commit |
| Prepare PR (`thras pr prepare`) | Read-only GitHub query; developer verifies the observed head and creates the PR manually ([ADR-0014](../../adr/0014-hand-off-github-pull-request-creation.md)) |
| Destructive reset, forced push, editing Git internals outside broker | Deny by default |

**Commit proposal:** review a single ticket's attributed edits, or the single task for work without tickets. Bind the review, task and workspace, base commit, branch, agent patch and proposed tree fingerprints, index state, commit message, verification evidence, and expiry. Reject mixed paths, ambiguous attribution and unknown edits. Revalidate the reviewed diff, base, branch, index and tree before publication. Stage exactly approved changes and preserve unrelated staged, unstaged and untracked work. A passing check is evidence of the exact proposed tree only if it ran against that tree; label checks run in a different or dirty checkout as historical and say when no check ran.

**Push proposal:** support an ordinary non-force GitHub HTTPS branch update only. Display the exact destination and every outgoing commit; several separately approved ticket commits may share one push. Refuse unreviewed outgoing commits, destination or outgoing-set drift, and unsupported transports or custom helpers.

**PR preparation:** use `gh` only to read published refs. Show the repository, base and head branches, observed commits, title and body. The developer verifies the head and opens the PR in GitHub. Neither an existing PR approval nor a commit or push authorizes the CLI to create a PR.

**Broker boundary:** protection starts before any model tool runs in a Git-backed task, in direct mode and in a managed worktree. Refuse subprocess or MCP capabilities when the broker cannot enforce the Git boundary, even with an ordinary check approval or existing MCP grant. Preserve ordinary brokered reads and edits; the developer can run unconfined verification independently. Plain-directory tasks retain their existing tool rules and cannot make Git proposals. See [ADR-0013](../../adr/0013-enforce-git-approvals-from-task-start.md).

CLI: `thras diff`, `thras review`, `thras git propose`, `thras git approve PROPOSAL_ID FINGERPRINT`, `thras git push`, `thras pr prepare`. Creating a proposal has no Git write effect. See [human gates](#146-human-gates-preferences-and-long-term-memory) for the wait and resume contract.

### 14.4 Lightweight coding subagents — Core B ([ADR-0006](../../adr/0006-stage-coding-delegation.md))

**Entry and context:** `thras run --delegate` exposes delegation for that task only. The parent submits a foreground batch of read-only children or one writer, waits, and receives bounded structured results with evidence links. Children use the same Go agent loop and exact pinned provider, account and model. Each gets a fresh session with its assignment and selected repository context or pinned artifacts, not the parent's transcript, mutable context, or approval decisions. There is no nesting, mixed batch, detached execution, or automatic delegation in chat or M6 workflows.

**Child authority:** the Tool Broker intersects parent scope, task policy and child restrictions on every direct and nested dispatch, even if a tool was not advertised. Explorers read files in the selected workspace. Writers can only edit named workspace-relative files; existing file validation and stale-edit checks apply. Each edit is labeled as the child's action and individually approved through the normal approval mechanism; sensitive edits must go through the parent's existing workflow gate instead. Reviewers use only pinned inputs. Children cannot run project checks or shell, launch LSP or MCP, fetch docs, or perform Git actions. Code Mode is available only with its existing isolation check and cannot expand these permissions.

**Workspace leases and attribution:** live explorers share read ownership. An exclusive writer lease waits for live readers and other writers, spans the entire child run, and excludes other Thrasymedes mutations in that checkout across processes. Existing normal edit, check, undo and Git approval paths do not bypass it. A pinned reviewer does not need a live read lease once its inputs are captured. Workspace mode, session IDs and path aliases must not create separate leases for the same checkout. A lease does not constrain outside editors or processes and does not grant authority. Completed edits and checkpoints belong to the writer child's session and are linked, not copied, to the parent. Existing review and Git proposal commands use that owning session and retain independent approvals and drift checks.

**Independent review:** delegated review accepts only a completed writer child from the same parent run. Pin the attributable patch, spec or ticket, standards, available acceptance criteria and verification evidence using the M6 review path. Reject incomplete or ambiguously attributed changes. Omit the implementation transcript and approvals; report separate spec-compliance and code-quality findings tied to the pinned input fingerprint. Historical checks, advisory model findings and independent verification are distinct. Use `thras review run` for other completed sessions.

**Limits and accounting:** M7 allows two concurrent readers and four admitted children per opted-in task. Each child is limited to three model requests, six tool calls including nested calls, and 45 seconds including lease wait. Observe the parent's input ceiling and send a smaller output cap where supported; for ChatGPT plan routes, enforce and report local limits without claiming a provider-side cap. Record provider-reported usage by request and session and roll it up once across parent and children. Missing usage remains unknown. Report monetary cost only from relevant usage and versioned trusted pricing; otherwise report unknown. M7 does not add a pricing service.

**Cancellation and inspection:** record scope, parent and child IDs, wait/start/outcome and evidence references in private session journals. Parent cancellation stops waiting and active children and releases leases when they finish stopping; completed edits are not rolled back. `thras delegate status SESSION_ID` inspects locally without provider contact. After a crash, show unfinished children as interrupted and a started edit with no recorded result as an unknown tool outcome. Resuming the parent never recreates or replays a child, and children are not resumable top-level tasks.

See [ATS M7](ats.md#m7--lightweight-coding-delegation-b) for the scripted CLI exit gate on pinned TypeScript repositories.

### 14.5 Target C — Full parallel coding agents with isolated worktrees

Target C is an **explicit final capability**, not a prerequisite for the minimal Go loop and not an excuse to implement a distributed workflow system now. The architectural migration path:

1. **Keep** the B `DelegationSpec`, child sessions, tool broker, permissions, context handoffs, event IDs and result contract.
2. **Replace** single shared write workspace with `WorkspaceLease` per task worktree; different writers may hold leases to different worktrees concurrently.
3. **Add** a bounded ticket dependency scheduler (`ready`, `blocked`, `running`, `verified`, `integration-pending`, `integrated`, `conflicted`, `failed`) with per-ticket provider budgets.
4. **Add** patch/commit integration queue: review each pinned change, verify dependencies, detect merge conflicts, rerun affected tests and require user approval for Git commit and push as [ADR-0005](../../adr/0005-gate-git-actions-on-reviewed-proposals.md) specifies. PR creation remains manual under [ADR-0014](../../adr/0014-hand-off-github-pull-request-creation.md).
5. **Add** cancellation, deduplication and recovery semantics for task agents; no duplicate side effects on resume, and no merging from stale or unverified snapshots.
6. **Benchmark** against sequential B on real Node.js/TypeScript repositories. Do not ship concurrent writers if conflict/review overhead outweighs observed speed gains.

**No hidden shared-writer concurrency:** two coding agents may work simultaneously **only in distinct isolated worktrees** in C. Separate worktrees protect working trees but not provider credentials or host OS; process sandbox and network policy remain required. Review/QA and integration remain part of the coding agent product rather than becoming a general-purpose task orchestration service.

### 14.6 Human gates, preferences and long-term memory

- M6 persists alignment, QA, and Git human gates with an ID, action fingerprint, owning task/workspace, and any expiry. A noninteractive wait outputs `WAITING_APPROVAL`, the ID and fingerprint, and exits with code `3`. Inspection or plain resume does not approve anything. An explicit matching decision is required; revalidate the action and workspace before advancing or executing. Refuse expired, stale, or cross-action approvals. Record a side-effecting action's start and result separately. If the result is missing, report an unknown outcome and do not automatically retry. Ordinary approval prompts for individual edits and checks are not converted to durable gates.
- Compile user/project/task preferences into a scoped snapshot; check each against hard security/tool policy and mark `ACTIVE`, `INAPPLICABLE`, `CONFLICTING` or `UNSATISFIABLE`. `thras prefs explain` shows why a rule was omitted. A preference to run tests longer than a policy cap is reported as infeasible or addressed by an approved alternative; it never silently overrides a timeout.
- Persistent **project memory** is separate from agent session transcripts and preferences: scoped facts, decisions and resolved codebase patterns with provenance, timestamp and invalidation/review state. Retrieval starts with lexical/BM25-style indexing or another small deterministic mechanism; avoid a vector database until measured need. A remembered project fact is evidence/context, **not a hard instruction**. Allow inspect and forget; only explicit developer action creates or updates a durable record. Changes to the referenced code/ADR mark the record stale and exclude it from retrieval until reviewed.
## 15. Configuration

The M1 route settings below are read from trusted user `~/.config/thras/config.yaml`. Select a direct route alias with `--model primary` or set it as the `model.default_route`. To choose a specific custom endpoint and model for this invocation, use `--endpoint ENDPOINT --model MODEL_ID`. A `chatgpt-plan:active` account points to the fixed OpenAI Responses origin shown here. Changing an alias does not change a saved route. Legacy round-robin declarations are rejected before inference and cursor writes. `--provider openai` bypasses user route configuration; malformed ambient YAML without an identifiable default does not prevent ordinary API-key startup without an explicit model. A selected route does not fall back on setup, authorization, or inference failure.

```yaml
schema: thras.config/v1
model:
  default_route: primary
providers:
  openai-main:
    kind: openai-responses
    base_url: https://api.openai.com/v1
  lab-a:
    kind: openai-chat-completions
    base_url: http://127.0.0.1:8000/v1
  lab-b:
    kind: openai-chat-completions
    base_url: http://127.0.0.1:8001/v1
accounts:
  chatgpt:
    endpoint: openai-main
    credential: chatgpt-plan:active
  gateway-a: {endpoint: lab-a, credential: env:LAB_A_KEY}
  gateway-b: {endpoint: lab-b, credential: env:LAB_B_KEY}
routes:
  primary: {account: chatgpt, model: "<listed-model-slug>"}
  custom-a: {account: gateway-a, model: "<supported-model-id>"}
  custom-b: {account: gateway-b, model: vendor/coding-model}
workflow:
  strategy: adaptive-phases
  default_posture: standard
  auto_phase_selection: true
  allow_manual_phase_override: true
  per_ticket_fresh_session: true
  fresh_readonly_review: true
  ticket_tracker: local-markdown
  default_review_axes: [spec-compliance, standards-compliance]
  skills:
    grill: grill-with-docs
    implement: implement
    review: code-review
  budgets:
    max_review_turns: 8
    max_rework_loops: 2
workspace:
  default: direct
  auto_worktree_for: [multi-ticket, controlled, parallel-writing]
  checkpoints: true
  conflict_aware_restore: true
git:
  commit: require-explicit-approval
  push: require-separate-approval
  create_pr: require-separate-approval
review:
  cli_diff_review: true
  bind_approvals_to_snapshot: true
platform:
  primary_os: darwin
  primary_languages: [typescript, javascript]
code_intelligence:
  primary: typescript-language-server
  use_project_typescript: true
memory:
  persistence: local
  require_provenance: true
```

Names are examples, not final API contracts. Model IDs are placeholders; credentials are referenced rather than stored. Multiple custom endpoints are ordinary `providers:` entries of compatible API protocol kinds. A missing or unsupported capability is an error/explicit unknown, not grounds to fabricate behavior. Installing an external skill requires explicit consent, source provenance and package/skill version pinning.
## 20. Engineering workflow source notes: two Matt Pocock videos and implementation references

**Video A:** AI Engineer, *Full Walkthrough: Workflow for AI Coding*, April 24, 2026, approximately 96 minutes. URL: https://www.youtube.com/watch?v=-QFHIoCo-Ko

The talk walks through research/prototyping, interrogation/alignment ("grilling"), PRD as destination, ticket decomposition into tracer-bullet vertical slices with dependencies, implementation with agent/TDD, human-in-the-loop review, deployment/monitoring and codebase design for agent effectiveness. Timelines and descriptions were cross-checked against AI Engineer's published video description and transcript-derived analyses. Claims about an exact 100k/140k "smart zone" are treated as observations/hypotheses, not hard runtime constants.

**Video B:** Matt Pocock, *mattpocock/skills: A complete AI Coding workflow, end-to-end*, July 16, 2026, approximately 17 minutes. URL: https://www.youtube.com/watch?v=M6mYodf0dJM

The walkthrough demonstrates installation/setup and the skill chain `grill-with-docs → to-spec → to-tickets → implement → code-review`; simpler tasks can skip spec/tickets, while per-ticket fresh contexts and separate review help longer tasks. This summary was cross-checked against timestamped third-party notes and the official skills repository. **Caution:** YouTube player did not expose full transcripts in this research environment; timestamped secondary analysis and actual source files, not direct playback, supported the design decisions.

**Primary repository (checked 2026-11-19):** https://github.com/mattpocock/skills

Directly consulted:

- `skills/engineering/grill-with-docs/SKILL.md` — interview + domain docs orchestration.
- `skills/engineering/to-spec/SKILL.md` — spec as outcome, testing seams, scope decisions.
- `skills/engineering/to-tickets/SKILL.md` — verifiable vertical slices, dependency edges, expand–contract exception.
- `skills/engineering/implement/SKILL.md` — TDD, focused checks, review.
- `skills/engineering/implement-spec/SKILL.md` — task-graph frontier, fresh agents/worktrees, integration branch; *later enhancement only for Thrasymedes*.
- `skills/engineering/code-review/SKILL.md` — standards vs spec axes and fresh reviewers.
- `skills/engineering/tdd/SKILL.md` — red–green, behavioral test seam, vertical slicing.
- `skills/engineering/retro/SKILL.md` — trace-based environmental improvement and reducing implementer context load.

Secondary timestamp source: https://with-agents.dev/summaries/coding-with-agents/mattpocock-skills-complete-ai-coding-workflow/

**Decision rationale:** Adopt **engineering workflow semantics** and the compatible skill format; do not copy the entire evolving skill repository into Go. Keep flexibility to compose user-selected community skills while preserving the developer's approved personalization, authorization boundaries, tracing, provider routing and phase control.
