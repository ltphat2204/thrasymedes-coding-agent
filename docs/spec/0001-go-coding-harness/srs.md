# SRS-0001 — Thrasymedes system requirements

**Status:** Draft · **Revision:** 0.22

Derived from [PRD-0001](prd.md) and the [RFC proposal](rfc.md). Consult the [SAD](sad.md) for architecture, the [FSD](fsd.md) for behavior and the [ATS](ats.md) for evidence. The initial requirements apply to local macOS coding tasks.

| ID | Product requirement | System requirement | Design | Acceptance |
|---|---|---|---|---|
| <a id="sr-01"></a>SR-01 | PR-01 | Support interactive and one-shot coding with streamed events, cancellation, basic approvals, machine-readable output and a persisted session. Keep the six-response coding default; accept an explicit seventh response for a non-delegated direct one-shot run only. Record the override without changing the existing deadline, tool budget, routing or approvals. | FSD §§7–8, 12; [CLI budget behavior](fsd.md#opt-in-model-response-budget) | ATS M0; [M8 regression](ats.md#seven-response-opt-in) |
| <a id="sr-02"></a>SR-02 | PR-02 | Keep multiple verified ChatGPT registrations with isolated credentials and at most one explicitly selected active account, separate from custom endpoint credentials. Fetch live catalogs per selected connection or endpoint. Select the route and model for new sessions from CLI flags or a user-configured direct default. Pin the endpoint, account, and model through resume, and support protocol-specific tool continuations. Report capability evidence and usage, preserve unknown quota, reject legacy round-robin routes before network or cursor writes, and never rotate accounts or fall back to a different route after failure. | [FSD §6.7](fsd.md#67-provider-management-dedicated-early-milestone-m1) | [ATS M1](ats.md#m1--dedicated-provider-management) |
| <a id="sr-03"></a>SR-03 | PR-03 | Broker all tool calls under a common policy. Persist Code Mode scripts, trace nested calls and enforce bounded results. Offer Code Mode automatically when worker isolation is verified and disable it otherwise. Save auto-discovered root npm check commands and definitions per session, refuse stale definitions, and require explicit approval per direct run. Scripts can read bounded completed check logs from their own session but cannot execute checks or shell. Report partial edits without rollback or replay. | [FSD §10](fsd.md#10-code-mode-required-detailed-design) | [ATS M2](ats.md#m2--code-mode--macos-safety-vertical-slice) |
| <a id="sr-04"></a>SR-04 | PR-04 | Budget context per model, bound compaction attempts, and report context exhaustion with actionable guidance. Preserve access to historical evidence, resume without replaying recorded actions or approvals, and support explicit handoffs into fresh sessions. | [FSD §§9](fsd.md#9-context-management-and-compaction), [12](fsd.md#12-persistence-resume-and-safety) | [ATS M3](ats.md#m3--context-compaction-and-persistence) |
| <a id="sr-05"></a>SR-05 | PR-05 | Default to direct mode and allow explicit, session-bound managed worktrees. Preserve pre-existing staged and working-tree changes, review only attributed agent changes, and refuse unsafe or unknown restores. Discover Node workspace metadata without execution; expose opted-in TypeScript/JavaScript definitions, references, hover, symbols, and diagnostics. | [FSD §14](fsd.md#14-macos-first-code-intelligence-workspace-git-review-and-coding-delegation-platform-workspace-git-and-delegation-decisions) | [ATS M4](ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) |
| <a id="sr-06"></a>SR-06 | PR-06 | Load repository instructions and workspace skills, enforce reviewed MCP grants and scoped documentation fetches through the broker, support observational typed hooks, keep project memory inspectable and revocable, and support explicit preference editing, resolution and explanation. | FSD §§11, 13, 15 | ATS M5 |
| <a id="sr-07"></a>SR-07 | PR-07 | Default to deterministic adaptive routing from task signals and active structured preferences. Persist workflow decisions and human gates. Run tickets serially with fresh implementation and read-only review; gate the next writer on the preceding edited ticket's approved commit in Git-backed workflows. Enforce Git protection from task start. Bind per-ticket commit and push to distinct reviewed proposals and reject stale or unknown actions. Prepare PR details read-only for manual creation ([ADR-0014](../../adr/0014-hand-off-github-pull-request-creation.md)). | [FSD §§13–14](fsd.md#adaptive-workflow) | [ATS M6](ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals) |
| <a id="sr-08"></a>SR-08 | PR-08 | Require explicit CLI opt-in and run fresh children under the parent's pinned model route and narrower broker permissions and budgets. Permit bounded concurrent readers and enforce an exclusive writer lease across processes in the selected workspace. Preserve individual edit approvals and child-owned attribution; bind delegated review to pinned evidence from a completed writer child. Propagate cancellation, preserve inspectable lineage, usage and cost uncertainty, and never replay interrupted child actions. | [FSD §14.4](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) | [ATS M7](ats.md#m7--lightweight-coding-delegation-b) |
| <a id="sr-09"></a>SR-09 | PR-09 | Provide a full-screen TUI on shared application services with CLI parity for sessions, permissions, approvals, stop and recovery. Keep per-edit approval by default; allow an explicit new-session opt-in for eligible main-agent direct edits only, without carrying the opt-in across resume or relaxing other gates. Verify an end-to-end task and these boundaries internally before inviting developer pilot participants. | [FSD §7.2](fsd.md#72-tui-acceptance-gate), [FSD §7.3](fsd.md#73-m9-session-auto-write) | [ATS M9](ats.md#m9--required-full-screen-tui) |
| <a id="sr-10"></a>SR-10 | Core evaluation | Produce deterministic milestone evidence and independently grade the bounded public diagnostic benchmark through the production CLI. Preserve private traces and publish a redacted diagnostic report. Require matched coding and safety evidence to exit M8 and begin M9; gather opt-in pilot feedback only after internal TUI acceptance. | [ATS §21](ats.md#21-evaluation-system--exactly-two-levels-normative-v09), [ADR-0015](../../adr/0015-isolate-internal-benchmark-grading.md) | ATS M0–M8 and M8.5; [M8-AC-01/02/03/05](ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization) |

## System constraints

1. The default executable is Go-native; no dependence on Pi/Node.js/TypeScript.
2. Thrasymedes owns skills, instructions, MCP configuration, hooks, permissions, sessions and context policy. It may read portable formats used by other tools, but never implicitly load another agent's whole configuration.
3. Thrasymedes also owns its **agent loop**, model request construction, tool dispatcher, context budgeter, compactor and event log. It must not embed another agent-loop framework.
4. Reuse libraries for the MCP standard, Agent Skills parsing/conventions, YAML/JSON, a JavaScript interpreter, databases, and provider clients when convenient.
5. Thrasymedes owns scoped personal preferences, workflow selection, feedback provenance, and observable decisions. None may bypass tool authorization or silently rewrite safety policy.
6. Start with deterministic routing and explicitly approved preferences. Learning and more sophisticated routing are incremental improvements, not prerequisites for a usable daily driver.
7. Model provider access is **P0**, owned by Go adapters: the harness performs the actual model API request, streaming, tool-call round trip, provider-specific continuation, and usage accounting. It never invokes another coding-agent CLI as a model provider.
8. Ship a fully usable **command-oriented CLI** before any full-screen TUI. The TUI is **required after the coding harness core and CLI stabilize** and uses the same application services, policy and event stream; the TUI must never contain agent-loop logic.
9. **Provider Management is a separate milestone** after the M0 basic API implementation. Its subscription route may be delivered first to unblock M0 live acceptance. The live gate still requires actual evidence.
10. **Adaptive workflow is task-phase selection, not just a risk profile**: align/code-investigation/prototype/spec/ticket/implement/review/QA stages are optional and chosen by scope; keep `focused|standard|controlled` as the separate safety/effort axis.
11. Work units should fit in a fresh context when feasible. Use **fresh sessions at ticket and review boundaries**, compaction within a unit, durable handoff pointers between units. Skills provide methods; Go workflow engine owns state and evidence.
12. The target platform is **macOS** and primary repository ecosystem is **Node.js / TypeScript / JavaScript**; the harness and Code Mode worker remain Go-native (no Node.js needed to start Thrasymedes itself).
13. **Workspace mode is Hybrid:** direct mode with non-destructive checkpoints for routine tasks, isolated worktree per risk/multi-ticket task and eventual per writing subagent. Git worktrees are not OS sandboxes.
14. **Commit and push require separate explicit approvals** bound to a precise proposal and content fingerprint. Neither shell nor nested Code Mode may bypass these gates. The CLI may prepare PR details but does not create PRs ([ADR-0014](../../adr/0014-hand-off-github-pull-request-creation.md)).
15. **Lightweight coding subagents are required for core complete:** fresh bounded child sessions, scoped capabilities, parallel read-only code inspection/review, and one active writer per workspace. No open-ended research agents.
16. **Parallel writing agents are the architectural target, not part of the initial core:** each writer owns a separate isolated worktree and changes are integrated only through validated, reviewable proposals.
17. Security is enforced by OS capabilities/policies and the broker, **never by Goja VM confinement alone**. If the M2 worker boundary cannot be verified, disable Code Mode without override, explain why, and retain existing direct-tool rules.
18. Compaction must terminate deterministically; human gates are durable and resumable, not unbounded process waits.

## 3. Capability matrix

| Capability | MVP (P0) | Later | Implementation notes |
|---|---|---|---|
| Agent loop | Yes | — | Own Go loop, streaming, tool cycles, cancellation |
| **CLI / JSONL interface** | **Yes, P0** | — | Headless and line-oriented commands, machine-readable events, approvals |
| **Full-screen TUI** | **Required post-core** | — | Add after stable CLI + core, shared app API and event model |
| **Provider Management** | **Yes, M1** | Other native providers out of scope | Multiple explicitly activated ChatGPT registrations with isolated credentials; explicit endpoint/model selection; live model listing, pinned routes, quotas, tool continuations, and usage; legacy pools rejected without fallback |
| Registry & dispatch | Yes | — | Strict schemas, common result types |
| Repo discovery | Yes | AST navigation | Git, glob, grep, read, AGENTS.md; Node.js workspace detection |
| Just-in-time retrieval | Yes | Optional custom index | grep/glob plus LSP definition/references/symbols/diagnostics before daily driver |
| Code editing | Yes | Fuzzy/AST | Exact replace, atomic write, checkpoint journal, patch and collision checks |
| Test/repair feedback | Yes | Sophisticated verifier | Tool output returned to loop, max retries |
| Sessions | Yes | Branching | Append-only JSONL, checkpoints, resume |
| Context accounting | Yes | Better estimators | Per-segment budget, provider usage reconciliation |
| Auto/manual compact | Yes | Incremental | Summary, retain tail, protected facts, rollback |
| Permissions | Yes | Policy DSL | One authorization path for direct and nested calls |
| Budgets & loop guard | Yes | Adaptive budgets | Turns, tokens, time, total tool calls, repetitive commands |
| Code Mode | Yes | Parallel calls | Script artifact, isolated worker, tool broker, trace, bounded result |
| Skills and instructions | Near MVP | — | Standard SKILL.md progressive disclosure |
| MCP | Near MVP | OAuth expansion | Official MCP Go SDK, tool broker integration |
| Hooks | Near MVP | External hook packs | Typed internal lifecycle hooks |
| Todo/plan | Optional simple | — | No mandatory planning framework |
| OS sandbox | Platform-dependent | Hardened profiles | macOS capability-detected OS isolation; Code Mode process isolation is not itself a sandbox |
| **Coding subagents** | **Required pre-daily-driver** | **Parallel coding later** | Same Go loop; fresh bounded child sessions; parallel read-only; single writer lease per workspace |
| **Parallel writing agents (target C)** | No | **Post-core end-state** | One writing child per isolated worktree; DAG scheduling, conflicts, integration and approval |
| Background coding jobs | Post-core | Managed supervisor expansion | Detached builds/tests or bounded coding tasks, resumable state; not a research task service |
| TypeScript/JavaScript LSP | Near-core | More languages / persistent cache | Use typescript-language-server + project TypeScript; no custom language server |
| Git + diff review | **Yes** | Rich TUI diff | Agent-only diff, safe checkpoints, human review, proposal-bound commit/push gates, read-only PR handoff |
| Persistent project memory | Near-core | Better lexical ranking | Provenanced decisions, repo facts, retention/invalidation, explicit forget; not auto-approved preferences |
| Documentation fetch | Near-core | Optional broader providers | Bounded allowlisted fetch for coding documentation, SSRF/network policy enforced |
| Personalization (explicit/scoped) | **Near MVP (required)** | — | Layered preference sources, provenance, explain, no implicit learning |
| Adaptive phase-aware coding workflow | **Near MVP (required)** | Automatic delegation and target-C parallel tickets | Optional grill/spec/tickets/implement/review/QA + orthogonal focused/standard/controlled posture; deterministic selection, override + safety floor |
| Feedback-driven learning | Foundation near MVP | P2 optimization | Observations → proposals → approval → scoped activation → regression; never silent policy edits |

Near MVP = phase following the safe, functioning single-agent vertical slice. It is required for a mature daily driver but not for the first working prototype. **A daily-driver release is incomplete without scoped personalization, adaptive coding workflow and B lightweight coding delegation**, even if autonomous preference learning is deferred.
