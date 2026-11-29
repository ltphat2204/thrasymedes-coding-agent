# SAD-0001 - Thrasymedes software architecture description

**Status:** Draft · **Revision:** 0.20

This document describes the system structure, component boundaries, and shared interfaces that support the [SRS](srs.md). The [FSD](fsd.md) describes functional behavior, and the [ATS](ats.md) defines acceptance evidence. See the [RFC decision index](rfc.md#accepted-decisions) for the underlying ADRs.

Section numbers follow RFC-0001 v0.9 for traceability. The package tree describes the current implementation; examples of interfaces are illustrative.

## 4. Logical architecture

```mermaid
flowchart TB
    CLI[Go CLI: text/json/jsonl]
    TUI[Future Go TUI: full-screen]
    APP[Application API + typed callbacks]
    LOOP[Own Go Agent Loop]
    CTX[Context Builder + Budgeter + Compactor]
    PROV[Provider Registry + Model Router]
    ADAPTERS[OpenAI Responses / OpenAI-compatible Chat Completions]
    SESSION[Session JSONL + Provider Opaque State]
    AUTH[Policy + Approval]
    BROKER[Tool Broker]
    CODE[Code Mode: Go Worker + JS Interpreter]
    TOOLS[Read / Write / Edit / Shell / Search / MCP]
    TRACE[Trace Files]
    RES[Instructions / Skills / Hooks]
    PREF[Personalization + Feedback]
    WF[Adaptive Workflow Selector]
    PROJECT[Node Project Detector + TypeScript LSP]
    WORKSPACE[Hybrid Workspace + Mutation Journal]
    GIT[Git Proposals + Human Review]
    DELEGATE[Lightweight Coding Delegation]
    MEMORY[Provenanced Project Memory]

    CLI <--> APP
    TUI -. post-core, same API .-> APP
    APP <--> LOOP
    APP --> WF
    APP -->|Sign-in, model catalog, and route selection| PROV
    PREF --> WF
    PREF --> CTX
    WF --> LOOP
    LOOP <--> CTX
    CTX --> RES
    LOOP <--> PROV
    PROV <--> ADAPTERS
    LOOP <--> SESSION
    SESSION --> TRACE
    LOOP --> AUTH
    AUTH --> BROKER
    BROKER --> CODE
    BROKER --> TOOLS
    CODE -->|nested IPC brokered tools| BROKER
    BROKER --> TRACE
    BROKER --> PROJECT
    BROKER --> WORKSPACE
    WORKSPACE --> GIT
    APP --> DELEGATE
    DELEGATE -->|same loop / child session| LOOP
    DELEGATE --> WORKSPACE
    CTX --> MEMORY
    APP --> TRACE
```

**Go toolchain:** use Go 1.25+ for the current harness and pin any provider SDK versions.

**Core boundaries:** only the agent loop owns the turn state machine; only provider adapters speak provider wire protocols; only the broker executes agent-requested tools; only context manager builds model-visible context; only the application service exposes commands/events to CLI/TUI. No provider adapter can invoke shell/edit tools or silently run its own agent loop. The provider module owns sign-in, credential resolution, live model discovery, and route selection; the application exposes those operations to the CLI. ChatGPT registrations have isolated local credentials and explicit active selection. New-session route selection uses CLI flags or a user-configured direct default; the session stores its resolved endpoint, account, and model rather than a mutable alias. Legacy round-robin routes fail before inference and cursor access. The ChatGPT connection is never a pool member. See [ADR-0008](../../adr/0008-use-chatgpt-plan-for-openai-inference.md).

**Dependency rule:** all tool calls — direct LLM, nested Code Mode, MCP or authorized hook calls — pass through the same broker, policy checks and tracing. In M2, the parent verifies macOS isolation before running any script. The worker has no ambient host filesystem/network/process access and can only reach the broker through bounded IPC. The broker does not expose shell or check execution to the worker. The application saves discovered npm project checks with the session; the broker verifies the saved definition and shows it for each direct approval. A script can retrieve only a bounded completed check log from its own session through the broker. Direct checks retain their existing trust rules. The future TUI is a consumer of events, not another harness implementation. See [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md).

**M3 context and persistence:** the application reads budget policy for the resolved model route once per invocation. The context manager builds and budgets the model view; provider adapters own its wire representation. The session journal owns attempt accounting and compaction checkpoints, and retains the original events. A summarization call uses the pinned adapter without dispatching broker tools. Local context and handoff inspection do not require provider access. See [ADR-0010](../../adr/0010-journal-compaction-attempts-and-checkpoints.md).

**M6 workflow and Git boundary:** the pure selector consumes typed decisions from the resolved M5 snapshot; the runner owns durable plans, ticket readiness, gates and handoff references. The existing agent loop runs each implementation or read-only review in a fresh session. The Git service reviews and commits changes from one ticket's implementation session and reports the approved commit back to the runner before it admits another writer. The broker establishes Git protection at task start, independently of the selected phases, and refuses unconfined model-requested capabilities. CLI and future TUI can inspect or resolve gates through the application, never through model tools. See [ADR-0013](../../adr/0013-enforce-git-approvals-from-task-start.md).

**M8 evaluator boundary:** a maintainer Node runner under `evals/` drives the production CLI and consumes its output and local evidence. It is not a runtime dependency, agent tool, or new CLI service. Hidden grading runs under the maintainer's authority, separate from the CLI and its project processes. See [ADR-0015](../../adr/0015-isolate-internal-benchmark-grading.md) and [ATS §21.2](ats.md#212-eval-runner-and-data-contracts).

## 5. Go package and module boundaries

```text
cmd/thras/                       # composition root, signals, exit, Code Mode worker entry
internal/
  domain/                        # gates and execution outcomes
    session/                     # session/workspace/review/Git receipt values
    workflow/, modelroute/       # pure phase and model-route selection
    guidance/, memory/           # advisory precedence and bounded recall rules
    codeintel/, mcp/, project/   # pure capability values
    textsafe/                    # pure redaction and bounded text operations
  usecase/
    agent/                       # agent loop, model/broker ports, prepared action policy
    session/                     # lifecycle, routes, workflow, Git/review, compaction, child execution
    toolbroker/                  # direct/nested scope, dispatch, Code Mode, hooks, planning reader
    delegation/                  # read-only child status (not child execution)
    provider/, resources/        # management/probe, guidance/preferences/memory operations
    workspace/, lsp/, mcp/       # workspace/undo, opt-in query, inventory consent
  infrastructure/
    session/                     # validated journal/envelopes, locked append and private snapshots
    sessionruntime/              # identity/journal/workspace/model/Git I/O port bindings
    provider/                    # account stores and model protocol adapters
    broker/                      # tool schemas, concrete preparation, secure effects and OS leases
    codemode/                    # verified isolation, worker and bounded IPC
    codeintel/                   # TypeScript LSP adapter
    resourceadapter/, mcpadapter/ # resource and inventory port bindings
    desktop/                     # system browser launcher
    github/                      # read-only published ref lookup
    guidance/, projectintel/, projectmemory/
  app/                           # enforced inward aliases and single-call compatibility forwarders
  presentation/
    cli/                         # commands, terminal prompts and wire formatting
```

The [shared API decision](../../adr/0023-share-the-application-and-tool-broker-between-presentations.md) does not introduce a second engine or an event bus. Orchestration lives in use cases with consumer-owned I/O ports; manual concrete selection lives at the executable. `internal/app` retains compatibility names only, with no adapter construction, lifecycle, concrete Session attachment or extension callbacks. The [all-source architecture guard](../../../internal/package_boundaries_test.go) walks every production Go file under internal and cmd, including build-tagged/platform-only source, rejects unclassified roots, applies full inward/I/O rules to app and use cases, and scopes the terminal unix exception narrowly. [Negative/positive sensitivity fixtures](../../../internal/package_boundaries_guard_test.go) and [whole-app forwarding/coordinator ownership checks](../../../internal/final_orchestration_test.go) supplement imports; imports alone cannot prove policy ownership. Only exact cmd/thras is the executable composition root. The TUI presentation package now consumes the shared lifecycle and management capabilities; the planned startup follow-up below must retain those inward boundaries. [Pinned deterministic evidence](../../../.scratch/clean-architecture/verification.md) is preparation, not M9 acceptance.

No mandatory `AgentEngine` interface: **Thrasymedes IS the agent engine**. Put interfaces around external services (model clients, storage, filesystem runner) only when they improve testability or reflect a real swap requirement.

### Planned pre-session TUI setup boundary

[ADR 0025](../../adr/0025-separate-tui-setup-defaults-from-session-authority.md) separates presentation startup from session creation. The executable dispatches zero-argument invocation to the existing TUI; presentation coordinates setup/account/save/open states without acquiring a session first. Shared provider/route application capabilities assess bounded non-secret local metadata and save a reviewed default against an expected configuration identity/version. Pure route validation and account-binding policy remain inward; trusted filesystem reads, preserving writes, cooperating-save locking, final version checks and atomic/durable publication (no-replace for missing files) belong to configuration adapters; existing-file rename is not compare-and-swap and only writers ignoring the lock can race the final check and rename. Both TUI and CLI resolve deliberate saved defaults through the same policy. Existing credential adapters retain all secret storage/browser flows; the session lifecycle still owns pins, leases and Open/Turn/Close. No presentation configuration I/O, startup inference probe, alternative journal or authorization engine is introduced. See [FSD §7.4](fsd.md#74-tui-startup-and-saved-default-routes) and [M9.1 acceptance](ats.md#m91--tui-startup-and-saved-default-routes). This boundary is planned, not implemented by this documentation update.

### Essential Go interfaces (illustrative, not drop-in production code)

```go
type ModelProvider interface {
    ID() string
    Capabilities(model string) ModelCapabilities
    Stream(ctx context.Context, req ModelRequest, onEvent func(ModelEvent) error) (ModelTurn, error)
}

type Tool interface {
    Definition() ToolDefinition
    Execute(ctx context.Context, input json.RawMessage) (ToolResult, error)
}

type ToolBroker interface {
    Invoke(ctx context.Context, call ToolCall, parentSpanID string) (ToolResult, error)
}

type Compactor interface {
    Compact(ctx context.Context, snapshot ContextSnapshot) (CompactionResult, error)
}
```

Important: `ToolBroker.Invoke` must perform schema validation, policy evaluation, approval, execution, output limiting, and trace persistence. A script interpreter or hook is never allowed to bypass it.

`usecase/session` opens/resumes sessions and maps application receipts to typed turn events. Infrastructure explicitly maps persisted envelopes to those receipts; presentation separately maps typed events to the unchanged CLI text, JSON and JSONL contracts. The agent builds provider-neutral requests and provider adapters translate wire protocols. `usecase/toolbroker` owns advertised and unadvertised scope, direct/nested dispatch, Code Mode saved-script/run/call/finish sequencing, nested budgets, approval-required propagation, completed/unknown classification, observation hooks and planning-only read consistency. Infrastructure supplies bounded artifact/script/trace reads, concrete prepared actions and the verified isolated worker; it does not run an alternative coordinator. The shared `agent.ExecutePreparedAction` records request before prompt, decision/start before effect, and result afterward. Started effects without results remain unknown. Concrete path/schema/freshness validation, mutation leases and atomic publication remain at I/O. Prepared actions never reach a presentation or provider.

### Required delegation + workspace interfaces (illustrative)

```go
type DelegationSpec struct {
    ParentSessionID  string
    Task             string
    ContextRefs      []string
    AllowedTools     []string
    WorkspaceID      string
    Mode             string // explore | review | exclusive-writer
    EditPaths        []string
    MaxModelRequests int
    MaxToolCalls     int
    MaxDuration      time.Duration
}

type ChildRun struct {
    ID        string
    SessionID string
    Status    string
    TraceRef  string
    ResultRef string
}

type WorkspaceLease interface {
    AcquireRead(ctx context.Context, workspaceID string) (func(), error)
    AcquireWrite(ctx context.Context, workspaceID string) (func(), error)
}
```

These contracts are scoped **per opted-in coding task**. The foreground coordinator in `usecase/session/delegate.go` starts the existing Go loop in fresh child journals on the parent's pinned route. It selects admission, role, paths, read/write lease intent and full child lease lifetime through the `DelegatedWorkspace` port; the coherent concrete adapter pair validates paths and binds OS enforcement. The inward broker scope intersects parent/task/child permissions for direct and nested dispatch. The coordinator retains the two-reader-or-one-writer batch, four-child admission cap, 45-second deadline, three model responses, six shared tool calls, 512 output-token reserve and bounded evidence-linked results; no child may delegate. Same-parent/task completed-writer review reuses the M6 pinned-review policy, not a second review engine. Workflow uses the same inward Open directly, with no whole-session construction callback.

`WorkspaceLease` coordinates checkout identity across processes. Live readers share the lease; an exclusive writer holds it across the child run and all in-harness workspace mutations respect it. The lease is not isolation or authorization. The child session owns its approvals, checkpoints and tool events; parent links and per-session usage support inspection without copying attribution or sharing mutable conversation state. See [ADR-0006](../../adr/0006-stage-coding-delegation.md) and [FSD §14.4](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006).

Full parallel writing (target C) adds per-child worktree leases plus an integration queue, **without changing** model adapters, the agent loop, tool schemas, context format, evidence IDs or parent/child session relationships.
