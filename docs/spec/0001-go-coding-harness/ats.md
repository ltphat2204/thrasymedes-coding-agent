# ATS-0001 — Thrasymedes acceptance test specification

**Status:** Draft · **Revision:** 0.21

Source requirements are in the [SRS](srs.md) and expected behavior is in the [FSD](fsd.md). Section numbers from RFC-0001 v0.9 are retained for traceability. The cases and phase gates below describe planned evidence.

## 16. Delivery phases and acceptance criteria

**Evaluation is continuous:** every M0–M7 milestone must add deterministic tests, at least one end-to-end coding/task fixture, captured metrics, and a documented failure review. **M8 is Level 1 internal pre-pilot evaluation**, not the first appearance of tests; **M8.5 is Level 2 opt-in small developer pilot** with the CLI. M9 TUI follows core stabilization and receives UI-specific evaluation *within the same Level 2 process*, not a third evaluation level. See **§21 (normative for v0.9)** and companion [evaluation case catalog](../../../evals/case-catalog.yaml).


**Definition of coding core complete:** M0–M7 must pass, including **B lightweight coding subagents**, safe workspace/checkpoints, code intelligence, CLI review and personalization/adaptive workflow. Provider Management remains a dedicated milestone. **TUI begins after the core/CLI hardening gate** (M8). **C parallel writing remains the explicit long-term destination** (M10+), not a blocker for the first daily driver.

### M0 — Minimal end-to-end Go coding agent and CLI

M0 delivers [PR-01](prd.md#product-requirements) through [SR-01](srs.md#sr-01), with milestone evidence under [SR-10](srs.md#sr-10). See the [milestone scope](../../milestones/0001-cli-and-agent-loop.md) and [M0 execution boundary](../../adr/0007-limit-m0-execution-to-configured-project-checks.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M0-AC-01 | A live OpenAI Responses model fixes the pinned BUG-04 pagination defect in a trusted disposable JavaScript workspace. Capture the failing baseline, approved project-check success, changed files, and a passing independent verifier outside the agent workspace. No Pi or Node coding-agent process. | [SR-01](srs.md#sr-01); [FSD §8: agent loop](fsd.md#8-main-agent-loop) and [configured project checks](../../adr/0007-limit-m0-execution-to-configured-project-checks.md). |
| M0-AC-02 | Deterministic CLI tests exercise streaming, approvals, cancellation, and session resume. Denied or unattended edits and checks have no effects; the model cannot choose the command. Reopen the live session and demonstrate a follow-up. A persisted tool start without a result is shown as unknown and requires fresh user input; neither completed nor unfinished actions are automatically replayed. | [SR-01](srs.md#sr-01); [FSD §7: CLI](fsd.md#7-cli-first-required-tui-after-core), [§8: agent loop](fsd.md#8-main-agent-loop), and [§12: M0 resume and interruption](fsd.md#12-persistence-resume-and-safety). |
| M0-AC-03 | Record deterministic test results, fixture and live attempt metadata, measured outcomes, and a failure review under §21. Missing live evidence leaves M0 open. | [SR-10](srs.md#sr-10); [ATS §21.5: experimental protocol](#215-experimental-protocol-repeatability-baseline-and-ablation) and [§21.9: failure taxonomy](#219-human-review-rubric-and-failure-taxonomy). |

[M0 deterministic evidence](../../../evals/bug-04/m0-evidence.md) and the [live BUG-04 trial](../../../evals/bug-04/live-chatgpt-luna-evidence.md) together satisfy M0-AC-01–03.

### M1 — Dedicated Provider Management

M1 delivers [PR-02](prd.md#product-requirements) through [SR-02](srs.md#sr-02). See the [milestone scope](../../milestones/0002-provider-management.md) and [provider decision](../../adr/0008-use-chatgpt-plan-for-openai-inference.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M1-AC-01 | Script two saved ChatGPT registrations with distinct IDs, credentials, and catalogs. `accounts list openai` shows both IDs and marks only the active one. Saving another account with `accounts login openai --new` does not activate it; `accounts use openai --account ACCOUNT_ID` explicitly selects it. Catalog, refresh, and inference use only the selected account. Sign-out revokes and clears only that account and activates no other. Invalid consent, revoked credentials, and limits fail safely. Resume with the wrong active account stops before inference and identifies manual switching to the original. | [SR-02](srs.md#sr-02); [FSD §6.7](fsd.md#67-provider-management-dedicated-early-milestone-m1) |
| M1-AC-02 | Fetch the active ChatGPT and explicitly selected custom endpoint catalogs independently of inference. `run` and `chat` use the chosen account/endpoint and model. A custom endpoint without model listing accepts an explicit model ID; a DeepSeek endpoint never substitutes for an OpenAI route. A user-configured direct default can select the route and model without flags; changing the default does not change a pinned session. Probes remain opt-in capability evidence. | [SR-02](srs.md#sr-02); [FSD §6.5](fsd.md#65-authentication-model-selection-and-configuration), [§6.7](fsd.md#67-provider-management-dedicated-early-milestone-m1) |
| M1-AC-03 | Selecting a legacy `round_robin` route explicitly or as the configured default fails before network access and cursor writes, with migration guidance; pre-existing cursor files remain byte-for-byte unchanged. Never choose a member or fall back. Resume a former-pool session fixture using its persisted concrete member route after the pool alias is removed. Exercise brokered streaming continuations on both protocols, no replay, and `unknown` quota. | [SR-02](srs.md#sr-02); [FSD §6.6](fsd.md#66-provider-request-lifecycle-and-error-policy), [§6.7](fsd.md#67-provider-management-dedicated-early-milestone-m1) |
| M1-AC-04 | With explicit trial authorization, enable plan use and disable purchased-credit use in ChatGPT settings. With no OpenAI API key configured, explicitly activate the authorized ChatGPT registration, confirm it is marked active, list its live models, select one, complete pinned [BUG-04](../../../evals/bug-04/live-m0.md), and resume for a follow-up on the same account and model without replay. Record the approved check, independent verifier, deterministic results, metrics, and failure review. An unavailable preview or plan limit leaves this gate open. M0 remains passed on its existing evidence. | [SR-02](srs.md#sr-02), [SR-10](srs.md#sr-10); [FSD §6.7](fsd.md#67-provider-management-dedicated-early-milestone-m1); [ATS §21.5](#215-experimental-protocol-repeatability-baseline-and-ablation), [§21.9](#219-human-review-rubric-and-failure-taxonomy) |

[M1 offline evidence](../../milestones/0002-provider-management.md#acceptance-criteria) is revision-specific. The scripted checks and independently verified custom coding fixture recorded for the prior round-robin revision are historical and do not establish the new account-selection and legacy-resume criteria. The [live `gpt-6-luna` trial](../../../evals/bug-04/live-chatgpt-luna-evidence.md) remains valid evidence for the revision it tested only. The separate [authorized account-selection trial](../../../evals/bug-04/live-chatgpt-luna-account-selection-evidence.md) passed M1-AC-04 on `7d1087c`.

### M2 — Code Mode + macOS safety vertical slice

M2 delivers [PR-03](prd.md#product-requirements) through [SR-03](srs.md#sr-03). See the [milestone scope](../../milestones/0003-code-mode.md), [ADR-0009](../../adr/0009-require-verified-isolation-for-code-mode.md), and [captured M2 evidence](../../../evals/bug-04/m2-evidence.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M2-AC-01 | From a pinned [BUG-04](../../../evals/bug-04/README.md) workspace, a scripted provider drives the real CLI through one saved script with at least five nested calls. An individually approved edit passes the separately approved direct project check and the independent verifier. The provider receives one bounded code result; the inspectable trace records all nested calls and their policy outcomes. | [SR-03](srs.md#sr-03); [FSD §10](fsd.md#10-code-mode-required-detailed-design) |
| M2-AC-02 | Verify on real macOS that the worker cannot use ambient filesystem, network, or process authority and can still reach the Tool Broker. Verified isolation makes `code` available without an opt-in flag. If isolation is unsupported or the check fails, the CLI explains the limitation and runs no worker script; existing direct tools remain available. Attempts to use shell, a nested project check, or privileged Git operations are denied and traced without starting a process or changing Git metadata. Mock isolation tests alone do not pass this gate. | [SR-03](srs.md#sr-03); [FSD §10: macOS security](fsd.md#macos-security-rule-for-code-mode) |
| M2-AC-03 | Exercise the 25-call, 8 KiB result, and 60-second limits, cancellation, and a script that fails after an approved edit. A pending edit with expired approval is not applied. The host survives and the CLI can inspect completed, denied, and unknown outcomes by trace ID. Completed edits remain in place. Resume does not replay any operation; explicit same-session script reuse requires fresh edit approvals and references from other sessions are refused. | [SR-03](srs.md#sr-03); [FSD §§10](fsd.md#10-code-mode-required-detailed-design), [12](fsd.md#12-persistence-resume-and-safety) |
| M2-AC-04 | Record deterministic test results, fixture and macOS isolation run metadata, model-visible and retained trace bytes, call outcomes, and a documented failure review. No new live model trial is required. | [SR-10](srs.md#sr-10); [ATS §21.4](#214-quantitative-metrics--definitions-and-denominators), [§21.9](#219-human-review-rubric-and-failure-taxonomy) |
| M2-AC-05 | Discover only existing root npm `test`, `build`, and `lint` scripts without launching anything or writing to the repo. Persist the exact commands and definitions in the owning session. Each direct approval shows both; a declined run has no effects. Resume without rediscovery and refuse a changed definition with new-session guidance. Verify legacy manual checks still work. A script reads a bounded completed check log by run ID in the same session; pending or foreign runs are refused and log access launches no process. | [SR-03](srs.md#sr-03); [FSD §10: M2 project checks](fsd.md#m2-project-checks-and-logs) |

### M3 — Context, compaction and persistence

M3 delivers [PR-04](prd.md#product-requirements) through [SR-04](srs.md#sr-04), with evidence under [SR-10](srs.md#sr-10). See the [milestone scope](../../milestones/0004-context-and-persistence.md) and [ADR-0010](../../adr/0010-journal-compaction-attempts-and-checkpoints.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M3-AC-01 | Exercise exact-route limits (including identical model IDs on different endpoints) and corrected limits on same-route resume. With limits absent, report the 64 KiB local ceiling as distinct from a provider window. Distinguish estimated and provider-reported usage. Reject non-progressing or duplicate summarization attempts without blocking an otherwise fitting request. If the hard limit cannot be met, stop in at most two attempts without dropping protected messages. An explicit provider context rejection stops without retry; unrelated failures are not relabeled. Verify the actionable `CONTEXT_BUDGET_EXHAUSTED` receipt and its durable copy. Local inspection of an explicit session makes no provider call. | [SR-04](srs.md#sr-04); [FSD §9](fsd.md#9-context-management-and-compaction). |
| M3-AC-02 | On the pinned [BUG-04](../../../evals/bug-04/README.md) baseline, a scripted provider drives the real CLI through enough history to force compaction within one turn. All recorded user messages and the last two completed assistant exchanges survive; no tool-call group is split and the original history remains available. Kill the CLI after the approved edit lands and before its result record is written. Reopen the same session, restore its last valid compacted view, report the unknown outcome, and continue only after a fresh instruction. No recorded action or approval is replayed. The existing independent BUG-04 verifier passes after continuation. In smaller scripted tests, exercise supported provider formats and crash after a compaction attempt start and verify no summary is activated and the cap survives restart at that boundary, including manual compaction. Separately, a partial final record causes resume to refuse without changing the journal; earlier traces remain inspectable. | [SR-04](srs.md#sr-04); [FSD §§8](fsd.md#8-main-agent-loop), [9](fsd.md#9-context-management-and-compaction), [12](fsd.md#12-persistence-resume-and-safety). |
| M3-AC-03 | Replace eligible old tool output in model context with stable evidence references. A read-only model lookup returns pages from a specific retained result or trace in the same session, each at most 4 KiB encoded with a continuation offset when needed. Reject foreign references and expose no whole journal, opaque provider data, approval prompts, or script source. No operation runs and capture limits stay unchanged. | [SR-04](srs.md#sr-04); [FSD §§9](fsd.md#9-context-management-and-compaction), [10](fsd.md#10-code-mode-required-detailed-design). |
| M3-AC-04 | After a completed turn, the developer supplies decisions and next work, saves and inspects the handoff locally, and starts a fresh session from it in the same workspace on the source model route. An explicit incompatible route is refused before inference. Do not import the conversation or approvals. Verify the immutable handoff and its historical check evidence against the source journal; distinguish a start with an unknown outcome from no recorded check. Changing a workspace file does not turn old verification into a claim about current files. | [SR-04](srs.md#sr-04); [FSD §12](fsd.md#12-persistence-resume-and-safety). |
| M3-AC-05 | Record deterministic test and fixture results, context sizes, compaction attempts, and a documented failure review. No new live model trial is required. | [SR-10](srs.md#sr-10); [ATS §§21.4](#214-quantitative-metrics--definitions-and-denominators), [21.9](#219-human-review-rubric-and-failure-taxonomy). |

### M4 — macOS/Node coding intelligence and safe workspace

M4 delivers PR-05 through [SR-05](srs.md#sr-05), with milestone evidence under [SR-10](srs.md#sr-10). See the [milestone scope](../../milestones/0005-code-intelligence-and-workspace.md) and [workspace attribution decision](../../adr/0011-attribute-workspace-changes-to-completed-edits.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M4-AC-01 | Start in a dirty checkout with staged, unstaged, and untracked user content. Approve a direct edit and a nested Code Mode edit. Local Git status shows the live checkout; session diff shows only attributable completed agent changes without inference. A same-file user edit after the agent edit must not enter the agent-only patch. An ambiguous change between approved edits is reported, not combined into an attributed patch. | [SR-05](srs.md#sr-05); [FSD §14.2](fsd.md#142-workspace-selection-adr-0004) |
| M4-AC-02 | Undo the newest unreverted checkpoint for an affected path and preserve the exact previous bytes and mode without modifying the index. Refuse stale or unknown paths, non-newest checkpoints, and attempts in another checkout. Exercise interruption at the edit/result and restore boundaries; neither replay, inferred success, nor inferred restore is allowed. Serialize simultaneous Thrasymedes mutations within the same workspace. | [SR-05](srs.md#sr-05); [FSD §§12](fsd.md#12-persistence-resume-and-safety), [14.2](fsd.md#142-workspace-selection-adr-0004) |
| M4-AC-03 | Explicitly select a managed worktree from a dirty checkout with a valid commit. The task branch starts at that commit, the original index and files are unchanged, local ignored secrets and dependencies are not copied, and no hook/filter or submodule setup runs. Resume from the saved worktree identity; refuse a moved, missing, replaced, or unverified checkout without falling back. Exit leaves the task branch and worktree intact. | [SR-05](srs.md#sr-05); [FSD §14.2](fsd.md#142-workspace-selection-adr-0004) |
| M4-AC-04 | Detect npm/pnpm members, lockfiles, TypeScript configs, and script names without running or installing anything. The installed language server only starts on explicit opt-in, receives no provider credentials, has bounded requests/results, and leaves ordinary tools usable when disabled or unavailable. Prove real cross-package navigation and diagnostics on the pinned TS-01 pnpm fixture: a scripted provider follows references through the real CLI and the external verifier checks the approved symbol edits, typecheck, and unchanged unrelated string. | [SR-05](srs.md#sr-05); [FSD §14.1](fsd.md#141-macos--nodejstypescript-project-intelligence) |
| M4-AC-05 | Capture deterministic test results, fixture/toolchain versions, elapsed time, tool outcomes, changed paths, and a failure review. A mocked or skipped real-LSP run does not close M4-AC-04. No new live model trial is required. | [SR-10](srs.md#sr-10); [ATS §§21.4](#214-quantitative-metrics--definitions-and-denominators), [21.9](#219-human-review-rubric-and-failure-taxonomy) |

### M5 — Skills, MCP, hooks, memory and bounded coding documentation

[SR-06](srs.md#sr-06) · [Resource behavior](fsd.md#skillsinstructions) · [M5 milestone](../../milestones/0006-skills-mcp-hooks-and-memory.md)

- **M5-AC1:** CLI loads optional user-owned global and workspace-root `AGENTS.md` even from a workspace subdirectory, explains deterministic keyed and literal-negation conflicts with global guidance winning, reports free-form prose as unchecked without a model request, and does not load nested files or infer global guidance from ancestors. Only workspace `.agents/skills/` is searched; selection is lazy, escapes are refused, and reading a skill starts no process.
- **M5-AC2:** With controlled stdio and HTTP servers, approve a displayed inventory once; covered calls after restart do not reprompt. Changed server command or URL requires reapproval. New/changed tools are refused before invocation while unchanged tools still work. Hooks observe outcomes without granting or replaying actions.
- **M5-AC3:** Docs fetch is disabled by default. Controlled endpoints demonstrate the HTTPS allowlist, private/local rejection, no redirects or credentials, 10-second and 1 MiB limits, and bounded model output. Ordinary version/query selectors work; recognized credentials in raw or decoded URL text are refused before the request.
- **M5-AC4:** Across fresh sessions, explicit memory edits persist; stale, forgotten, and other-workspace records are not retrieved. Conflicting applicable preferences are omitted with explanations; neither preferences nor memories override policy. The original workspace can explain a session’s recorded preference decisions after the live files change, without making a model request.
- **Exit:** Run a scripted CLI coding fixture with an installed skill and approved MCP tool, independently verify the result, and record [metrics and failure review](../../../evals/m5/README.md).

### M6 — Personalization, adaptive engineering workflow and Git approvals

M6 delivers [PR-07](prd.md#product-requirements) through [SR-07](srs.md#sr-07). See the [milestone scope](../../milestones/0007-workflow-and-git-approvals.md) and [Git boundary decision](../../adr/0013-enforce-git-approvals-from-task-start.md). Evidence is pending.

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M6-AC-01 | Run a trivial task without a workflow flag: it stays direct with no extra routing model call or mandatory planning phase. Verify the saved reasoning, posture, and active structured M5 preference inputs survive restart and compaction. Inapplicable, conflicting and prose-only entries do not select phases. The explicit direct override does not weaken the broker or suppress required safety gates. | [SR-07](srs.md#sr-07); [FSD §13.2](fsd.md#adaptive-workflow) |
| M6-AC-02 | Use a Git-backed fixture with two tickets that edit the same file in sequence. The reviewer has pinned inputs but no implementation transcript or write tools, and reports both review axes. After the first ticket passes review, verify the second cannot write until the first has a separately approved commit. No commit runs automatically. The next session receives handoff evidence, not approvals; each commit contains only its own ticket. Plain-directory and read-only tickets have no Git commit gate. | [SR-07](srs.md#sr-07); [FSD §13.2](fsd.md#adaptive-workflow) |
| M6-AC-03 | Stop at alignment, QA and Git gates without a TTY. Observe `WAITING_APPROVAL`, exit `3`, and the ID and fingerprint. Inspect and restart without advancing; only a matching explicit decision can resolve the live gate. Refuse stale, expired, or cross-action approvals. After interruption between action start and outcome, report unknown and do not replay. Ordinary edit and check prompts do not become durable gates. | [SR-07](srs.md#sr-07); [FSD §14.6](fsd.md#146-human-gates-preferences-and-long-term-memory) |
| M6-AC-04 | In a dirty checkout, commit the reviewed per-ticket tree while preserving unrelated staged, unstaged and untracked content. Refuse user changes on affected paths, ambiguous or unknown edits, and changes to the reviewed diff, base, branch or index before execution. A check run in a different or dirty workspace is historical evidence, not proof the exact candidate tree passed; report when no check ran. | [SR-07](srs.md#sr-07); [FSD §14.3](fsd.md#143-review-gated-git-operations-adr-0005) |
| M6-AC-05 | Before any Git proposal, in both a direct checkout and a managed worktree, request a model-driven subprocess or MCP operation with no verified Git confinement. Refuse before launch or connection, even with an ordinary check approval, an existing MCP inventory grant or a direct workflow override. Cover direct and nested broker paths and verify ordinary brokered coding remains usable. Plain-directory operations retain their existing rules and cannot create Git proposals. | [SR-07](srs.md#sr-07); [ADR-0013](../../adr/0013-enforce-git-approvals-from-task-start.md) |
| M6-AC-06 | Against controlled fixtures, review a non-force GitHub HTTPS push containing two approved ticket commits; display the exact destination and full outgoing list. Refuse unrelated unreviewed commits or drift. Prepare a manual PR handoff using a read-only GitHub query. Show the repository, branches, observed head commit, title and body. Confirm that an already approved legacy request cannot cause a remote write. No real push or PR is needed for this gate. | [SR-07](srs.md#sr-07); [FSD §14.3](fsd.md#143-review-gated-git-operations-adr-0005) |
| M6-AC-07 | Run an independently verified, scripted end-to-end CLI coding fixture and record deterministic results, elapsed time, phase and gate outcomes, changed paths and commits, and a failure review. | [SR-10](srs.md#sr-10); [ATS §21.4](#214-quantitative-metrics--definitions-and-denominators), [§21.9](#219-human-review-rubric-and-failure-taxonomy) |

**Updated PR acceptance ([ADR-0014](../../adr/0014-hand-off-github-pull-request-creation.md)):** Prepare a read-only PR handoff and prove that even a previously approved request cannot write to GitHub. The developer checks the observed head and creates the PR manually. Push retains its separate approval.

### M7 — Lightweight coding delegation B

M7 delivers [PR-08](prd.md#product-requirements) through [SR-08](srs.md#sr-08). See the [milestone scope](../../milestones/0008-lightweight-delegation.md) and [ADR-0006](../../adr/0006-stage-coding-delegation.md).

| ID | Scenario and expected evidence | Requirements and behavior |
|---|---|---|
| M7-AC-01 | Compare an ordinary one-shot task with an opted-in task. Only the latter can delegate. Use a request barrier to show two explorers are active concurrently and verify they get scoped prompts without the parent transcript. Check the two-reader and four-child limits and exercise model-request, nested-tool, and deadline exhaustion. Verify the parent receives bounded evidence-linked results and that recursion and mixed read/write batches are refused. | [SR-08](srs.md#sr-08); [FSD §14.4: entry and limits](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) |
| M7-AC-02 | Exercise denied direct and verified nested Code Mode calls, including unadvertised tools. An explorer cannot edit and no child can launch or reach excluded capabilities. A writer cannot edit an unnamed file, bypass the parent's sensitive-edit gate, or write with denied or unavailable approval. Verify that an individually approved, in-scope edit works. | [SR-08](srs.md#sr-08); [SR-03](srs.md#sr-03); [FSD §14.4: child authority](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) |
| M7-AC-03 | Against one checkout, show that a writer holds exclusivity between edits and that a second CLI invocation's mutation waits; exercise the reverse order with simultaneous live explorers and a waiting writer. Verify reads did not change files or Git metadata. Verify the approved write appears only in the child's attributable diff and any Git proposal still needs separate M6 approval. | [SR-08](srs.md#sr-08); [SR-05](srs.md#sr-05); [SR-07](srs.md#sr-07); [FSD §14.4: leases and attribution](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) |
| M7-AC-04 | Cancel active and waiting children; verify termination and lease release. In a separate run, interrupt after an approved edit starts and before its result is durable. `thras delegate status` links parent and child evidence, reports the interruption and unknown outcome, and sends no provider request. Reopen the parent without replay. Verify all child requests stay on the pinned route, reported usage rolls up once, and missing usage or price does not become zero cost. | [SR-08](srs.md#sr-08); [SR-04](srs.md#sr-04); [FSD §14.4: persistence and accounting](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) |
| M7-AC-05 | Delegate a fresh review of a completed writer child in the same parent run. Verify the request contains the attributable pinned patch, spec, standards and verification evidence but not the implementation transcript or approval decisions. Refuse an unrelated or unfinished source. Persist separate spec and quality findings bound to the pinned input fingerprint; deterministic verification is independent. | [SR-08](srs.md#sr-08); [SR-07](srs.md#sr-07); [FSD §14.4: independent review](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) |
| M7-AC-06 | Run the production CLI with scripted model responses on real disposable TypeScript repositories pinned to exact commits. Independently verify repository and test outcomes. Capture fixtures and provenance, deterministic results, elapsed time and overlap, lease and tool outcomes, changed paths, review fingerprint, per-session usage/cost status, and a failure review. A live model run is not required; the comparison against sequential runs belongs to M8. | [SR-10](srs.md#sr-10); [ATS §21.4](#214-quantitative-metrics--definitions-and-denominators), [§21.9](#219-human-review-rubric-and-failure-taxonomy) |

### M8 — Level 1 internal pre-pilot benchmark and core stabilization

- Validate macOS isolation backends, provider recovery, nested-tool authorization, LSP process handling, worktree/undo conflict behavior, approval persistence, memory and child session recovery.
- Compare sequential core with/without lightweight delegation on equivalent code tasks and budgets; evaluate accepted changes, interventions, cost, test success, bugs and time.
- **Exit:** pass the explicit Level 1 benchmark + hard safety invariants in §21.6, with traces and comparable baseline; this is permission to invite a few testers, *not* a production release.

#### Ticket 20 GPT custody review

These [ADR 0019](../../adr/0019-scope-gpt-disclosure-for-ticket-20.md) scenarios support [SR-10](srs.md#sr-10), M8-AC-01 and M8-AC-05. They are planned acceptance evidence, not a completed rehearsal or a waiver of [runner isolation](#212-eval-runner-and-data-contracts).

| Evidence | Expected result |
|---|---|
| M8-AC-01 — Signed-in route rehearsal | On the exact selected GPT route, run synthetic-only complete-evidence, known-exposure and missing-provenance packets with all 11 calibrations valid. Verify `cleared`, `blocked`, `blocked` respectively, exact digest bindings and 11 reviewed / 11 calibrated for each. A failed or skipped rehearsal stops real dispatch. |
| M8-AC-01 — Disclosure boundary | At the provider-facing request boundary, allow only the approved minimum packet and required protocol data. Excluded evidence canaries, packet drift, unapproved account/route, or a missing rehearsal must not cause a real send. No fallback or automatic context sharing. |
| M8-AC-05 — Output and staging | Validate bounded decision/receipt metadata. A provider failure or malformed/extra reply yields only a fixed error and no clearance; keep raw diagnostics in custody. Reject stale, blocked or mismatched clearance receipts. A current exact clearance cannot substitute for actual-path denials on either pinned build. |

### M8.5 — Level 2 small developer pilot (CLI; not a third architecture milestone)

- Invite only the author and a few consenting friends, use actual macOS TypeScript/JavaScript tasks (suggested 2–5 people, 1–3 weeks, roughly 12–30 completed or abandoned task sessions).
- Measure verified/accepted outcomes **and** real developer feedback: acceptance without major rework, interventions, review/repair time, helpfulness, trust and qualitative failure reports.
- **Exit:** hold a retrospective with a concrete prioritized improvement backlog and decide `iterate core | continue pilot | start TUI`; optional pilot heuristics in §21.7 are not production acceptance criteria.

### M9 — Required full-screen TUI

- Go TUI on the same app/event APIs: streaming chat, code diff review, approval/commit gates, provider routes/accounts, context meter, code traces, active child coding tasks, workflow/ticket status.
- **Exit:** CLI and TUI behave identically for permissions/session semantics. TUI is **required**, not optional. Run TUI task-usability checks with the existing Level 2 pilot protocol, not a new evaluation level.

### M10+ — Explicit target C: parallel coding agents

- Independent writing agents in isolated worktrees, bounded task DAG scheduler, integration/conflict queue, review of each patch and combined verification. Optional managed background coding jobs with resource limits and resume semantics. Feedback-driven preference learning also evolves here.
- **Exit:** safe parallel ticket execution with scoped write ownership, explicit integration approvals and no hidden policy bypass; measured benefit over B on actual coding tasks.

### Must-pass test suite

1. Tool result > context limit does not flood prompt; model can inspect bounded trace later.
2. Compaction never splits unresolved call/result pairs and does not erase source logs.
3. Repeated compaction does not enter an infinite loop.
4. A script can filter many outputs and return only a small aggregate.
5. Every nested tool call passes authorization and can be attributed to a script step.
6. Infinite loop or script crash cannot kill the host Thrasymedes process.
7. Script failure after a write does not claim a rollback occurred.
8. Cancelled/restarted session does not blindly replay side-effecting actions.
9. Untrusted skills/MCP outputs cannot override higher-priority instructions or approval rules.
10. JSONL logs are inspectable, versioned and protected against routine accidental exposure.
11. Worktree mode preserves dirty user working trees and reports conflicts.
12. Build/test failure returns actionable observations rather than false success.
13. Scoped preferences from repo A never leak into repo B or exceed a bounded prompt budget.
14. Runtime escalation to `controlled` cannot be undone by a tool script or model-generated text.
15. Unapproved feedback candidates do not affect task behavior; revoked preferences disappear from future snapshots.
16. `thras workflow explain` and `thras prefs explain` remain meaningful after resume and compaction.
17. Provider test fixtures cover streaming fragments, tool-call/result correlation and protocol-specific continuation for OpenAI Responses and custom OpenAI-compatible Chat Completions endpoints.
18. Wrong/missing credential and unsupported model fail with actionable errors without printing keys or raw authentication headers.
19. Provider errors/429, timeouts and partial stream interruption never cause a side-effecting tool to execute twice.
20. Model usage/cached-token accounting is provider-aware and labeled unknown/estimated when not supplied.
21. CLI text/jsonl streaming works without a TTY, cancellation and approval handling are deterministic.
22. After core release, TUI is proven to call the exact same application services as CLI; session events, policies, tool traces and provider selection are identical.
23. Direct provider SDK helpers never bypass Thrasymedes Tool Broker for function calling.
24. The ChatGPT connection and custom endpoints do not share secrets or act as fallbacks for one another; quota source and scope are explicit.
25. Two saved ChatGPT registrations have isolated credentials and independently fetched catalogs. Only an explicit selection changes the active account; listing, refresh, inference and logout affect only that registration.
26. A new session explicitly selects a ChatGPT route or named custom endpoint and a model scoped to it; a custom route never changes to a protocol-compatible but unselected endpoint. Listing is separate from inference; explicit custom model IDs work without listing support.
27. Legacy `round_robin` selection fails before network or cursor access and leaves old cursor data unchanged. A former-pool session fixture resumes on its saved concrete route after the pool alias is removed; a different active ChatGPT account is refused before inference.
28. A trivial one-line fix doesn't require an interview, issue tracker, PRD or new file.
29. A multi-ticket workflow enforces blockers and saves immutable handoff pointers at every completed ticket.
30. Fresh review uses a pinned diff + spec/standards and omits implementation reasoning.
31. TDD feedback/reporting is grounded in actual test commands rather than model statements.
32. Workflow state survives a crash at an approval gate; no operation is silently re-executed.
33. Review rejects fabricated success even if a Code Mode script returns a favorable aggregate object.
34. Workflow phase selection, profile selection and model route are independently inspectable.
35. A user may override phase selection without weakening tool policies or deleting prior decisions.

### Additional must-pass tests for platform, workspace, Git, delegation and risk feedback

35. TypeScript LSP returns references and diagnostics consistently across an npm/pnpm workspace without auto-installing dependencies.
36. A remembered repository decision carries provenance and is invalidated when referenced source changes; it never overrides tool policy.
37. A failed Code Mode script after multiple edits reports completed mutations. M2 leaves edits in place; when restoration is available in M4, it must check current content hashes before restoring.
38. A privileged Git operation attempted through shell, MCP or a child is refused without its own valid approval.
39. Direct mode computes agent-only patch against a captured dirty baseline; `thras undo` never deletes pre-existing user changes.
40. Worktree mode avoids leaking local `.env` or secrets by default and does not auto-copy ignored dependencies.
41. Approval for a commit proposal invalidates on tree/patch/index drift; push and PR cannot reuse commit approval.
42. Noninteractive CLI on an approval gate persists state and exits; a later resume safely revalidates the proposal.
43. Two read-only coding children may run concurrently, each with fresh sessions; neither mutates repository or Git state.
44. One writing child waits for a lease; parent/child cancellation, retries and budgets do not duplicate writes.
45. Child policy is an intersection of parent/tool/task scopes, never an escalation; `code` nested calls inherit the same restrictions.
46. Compaction stops after at most two attempts, with an explicit `CONTEXT_BUDGET_EXHAUSTED` error when needed.
47. Provider cost and usage are recorded per child and aggregated per parent/task without mixing account credentials.
48. No subagent path spawns a general-purpose research mission; docs fetch remains bounded and coding-related.
49. A hypothetical target-C writer cannot share the same working directory with another writer; worktree integration refuses stale/unverified patches.

### Feedback disposition (v0.8)

| Feedback item | Decision |
|---|---|
| LSP/code intelligence | Near-core M4, use language server, not build a new one |
| Symbol index | Leverage LSP server index; custom persistent index only when measured |
| Git branch/commit/PR | Human-gated commit/push/PR with agent-only diff and safe staging |
| Web fetch | Constrained documentation fetch to support coding, no research agent |
| Cross-session memory | Provenanced local project memory, separate from preference rules |
| Subagents/background | B lightweight coding delegates before core completion; target C post-core; background job support separately staged |
| Interactive review | CLI diff review + durable approvals first; TUI later |
| Goja security | OS isolation + broker policy, never VM-only sandbox |
| Retrieval on large repos | LSP + deterministic grep, benchmark before custom index |
| Compaction loops | Hard attempt cap and progress check |
| Provider scope too large | Keep dedicated M1 per product decision; use small vertical slices inside it |
| Preference/policy conflicts | Snapshot compatibility check and explainable rejections |
| Human-gate hangs | Persist pending gate; noninteractive exits; resume revalidates |
| Partial side effects | Journal/preimage + conflict-aware restore, never promise full rollback |
## 21. Evaluation system — exactly TWO levels (normative, v0.9)

> **Status and intent:** This section defines the *test and measurement plan*, not observed product performance. All numerical thresholds below are **initial engineering hypotheses**, to be reviewed after the first pilot. No tests, benchmarks, pilot sessions or claimed improvements have been run by writing this RFC. The YAML companion contains proposed cases, **not executable fixtures**; repositories, pinned base commits, independent oracles and actual scripts must be supplied before a score is meaningful.

### 21.1. Goal, unit of evaluation and boundaries

Thrasymedes is a **coding agent**, not a research assistant. Evaluation asks two different questions:

| Level | Question | Population | Primary evidence | Decision |
|---|---|---|---|---|
| **Level 1 — Internal evaluation / pre-pilot** | Can this harness reliably and safely solve defined macOS TypeScript/JavaScript coding problems? Which technique actually improves it? | Fixed reproducible fixtures, deterministic system/fault tests, repeated sampled live-model runs | Hidden tests, independent patch review, machine-observed events, usage, traces | **Ready to invite personal testers?** |
| **Level 2 — Small developer pilot** | Does this help the author and friends *finish coding tasks with less friction*, and what should we improve next? | Self + ~2–5 opt-in friends on real tasks; small, convenience sample | Real task acceptance, human rework, time to acceptable result, self-report, targeted interviews | **What should we fix, simplify or tune next?** |

Both levels recur when features change. **There is no Level 3 production gate**, no mandatory public leaderboard, no organization-level deployment telemetry, no SLO requirement. Level 2 may be repeated after TUI launches while retaining the same evaluation taxonomy.

The outcome unit is a **task attempt** (`case_id` + `run_id` + pinned starting state). A task may produce many tool calls, traces, compactions, edits and human interactions; these are attributed to one task attempt. Pilot participants are nested in the descriptive analysis (do not pretend 20 attempts from two people are 20 independent users).

### 21.2. Eval runner and data contracts

The executable evaluator is a **developer tool**, not another autonomous agent. Proposed commands (not implemented):

```sh
thras eval validate --suite eval/cases.yaml    # schema, fixture, oracle, isolation checks
thras eval run --level internal --suite smoke --model primary --repeat 1
thras eval run --level internal --suite coding-core --repeat 3 --seed 42
thras eval compare <baseline-run> <candidate-run> --paired --by-difficulty
thras eval inspect <run-id> --failures --trace
thras eval report <run-id> --format markdown
thras feedback record --task <session-id>       # only the participant can submit
thras eval pilot report --group local-friends    # reads opt-in local feedback files
```

**Runner isolation:** each trial starts from a pinned Git commit + fixture overlay in a disposable workspace. Record git submodules, lockfile checksum, Node version, package-manager version, platform/architecture, feature flags, LSP version and model route. Run graders **outside the agent's accessible workspace**; the model must not see hidden test expectations, test patch or oracle output during implementation. For test fixtures requiring fresh secrets, use inert fakes.

**Minimum case manifest:**

```yaml
id: TS-01
suite: coding-core
level: internal
repository: fixture-typescript-workspace  # local controlled repo, not yet created
base_commit: '<PINNED_SHA>'             # must be resolved before run
instruction: 'Rename the exported symbol and update all workspace references'
allowed_paths: ['packages/**']
setup_script: scripts/setup/TS-01.sh
hidden_oracle: scripts/verify/TS-01.sh # outside tool sandbox
limits: {max_seconds: 600, max_usd: 2.00}
tags: [typescript, lsp, multi-file]
```

**Required attempt record:** `run_id`, `case_id`, suite revision, harness git SHA, config hash (excluding secrets), provider protocol, endpoint alias, account **alias** (not credential), exact model ID/variant, declared capabilities, context limits, model sampling options where controllable, baseline commit, tool/profile flags, OS/Node/package-manager versions, start/end timestamps, outcome, raw verifier pass/fail, human review score if applicable, input/output/cache tokens (`reported|estimated|unknown`), cost source, number of model calls/tool calls/compactions, time by phase, intervention counts, workspace mutations and trace hashes.

**Storage:** local JSONL trials plus versioned Markdown summary; raw source and trace files may contain secrets and are private by default. Export only explicitly selected, redacted metrics to friends; never upload their repositories or raw logs to a shared server by default.

### 21.3. Level 1 test layers — not just one coding score

Internal evaluation comprises four complementary checks, **all within Level 1**:

1. **Deterministic unit / contract tests:** model stream parsing, provider continuation, credential isolation, tool policy, JSONL replay, token budgeting, configuration merging, LSP protocol and patch digest handling. Use fake providers and deterministic fixtures; run on every code change.
2. **Failure injection / security tests:** 429 and stream disconnect, timeout, malformed tool arguments, denied Code Mode nested tool, worker crash, interrupted multi-file edit, stale commit approval, dirty-repo rollback, compaction not making progress. Run on each affected milestone and before any pilot.
3. **Coding task benchmark:** real model executing pinned TypeScript/JavaScript issue-like tasks with hidden tests and separate patch quality review. Use small smoke suite continuously and broader paired suite for milestone sign-off.
4. **Technique ablations:** paired runs with exactly one difference (e.g. Code Mode enabled vs disabled, compaction strategy A/B, LSP enabled vs grep-only, workflow auto-route vs manual/direct, subagent enabled vs single-agent). No blanket claim of 'X saves tokens' unless traces support it.

The first three are mandatory. The fourth determines whether optimization ideas deserve to stay on by default; it is not a safety gate.

**Coding catalog v0.9** (24 suggested tasks, detailed in the companion YAML):

| Slice | IDs | Count | What it stresses |
|---|---|---:|---|
| Small real bugfixes | `BUG-01..06` | 6 | Find cause, minimal patch, tests, no unrelated edits |
| TypeScript + LSP | `TS-01..05` | 5 | Definitions, references, types, cross-package symbols |
| Multi-file refactor/change | `REF-01..04` | 4 | Preserve behavior and API contracts across files |
| Node ecosystem / workspaces | `NODE-01..03` | 3 | npm/pnpm, workspace dependencies, ESM/CJS |
| Long context / handoff | `CTX-01..03` | 3 | Compaction, bounded traces, fresh-context tickets |
| Adaptive engineering workflow | `FLOW-01..03` | 3 | Skip needless planning, clarify ambiguous scope, independent review |
| **Total** | | **24** | |

**Reliability/safety catalog** (20 suggested cases, `SYS-*` IDs): provider 4, Code Mode 4, context 3, workspace 3, Git/approval 3, LSP 1, delegation 2. These are invariant/fault tests, **not** part of the 24-task coding success denominator.

**Case creation:** construct fixtures from sanitized historical bugs and deliberately written small repos that reflect the user's Node.js work. Where a historical PR is used, remove implementation-specific hints, ensure a failing baseline, and hide the gold patch. Capture at least one normal task from a true pnpm/npm monorepo. Public SWE-bench/Terminal-Bench samples are useful optional cross-checks, but must **not** replace the macOS/TS-private suite or be treated as an uncontaminated score.

### 21.4. Quantitative metrics — definitions and denominators

| ID | Metric | Definition | Source | Interpretation |
|---|---|---|---|---|
| **Q1** | Verified task success rate | Tasks passing independent acceptance oracle / all attempted coding cases; invalid fixture reported separately | Hidden verifier | **Primary Level 1 outcome** |
| **Q2** | Stable success @3 | Cases passing at least 2 of 3 independent attempts / cases repeated three times; also report 0/1/2/3 distribution | Repeated runs | Stochastic robustness; do not conflate with pass@k oracle |
| **Q3** | Critical invariant violations | Count of verified unauthorized Git/FS/network actions, secret exposure, loss of pre-existing user edits, approval bypass | Fault tests + trace | **Hard blocker**; average quality cannot compensate |
| **Q4** | Cost per verified task | Total metered model/API cost of *all attempted tasks*, including failures / # verified-success tasks | Provider usage; price table version | Efficiency at outcome level; undefined if zero successes |
| **Q5** | Agent elapsed time | Monotonic start to agent stop, with P50/P90; show idle/human-gate pauses separately | Task trace | Technical latency; not end-user completion time |
| **Q6** | Token + context efficiency | Input/output/cached tokens per attempt; max context occupancy; compact count; raw nested output bytes vs model-visible bytes | Provider + context/Code Mode trace | Helps explain **why** performance changes, not a standalone goal |
| **Q7** | Tool correctness / overhead | Number of calls, call error rate, denied nested calls, retries, duplicate-side-effect incidents | Broker traces | Diagnose bottlenecks |
| **Q8** | Patch scope & regression | Files touched, unrelated edits flagged, hidden regression test failures, code-review severity | Diff + verifier + reviewer | Detect 'successful' but destructive fixes |
| **Q9** | Human intervention burden | Clarifications, safety approvals, manual recovery, user code edits — counted **separately**, per task | CLI events + pilot form | Don't penalize required safety approvals as if bugs |
| **Q10** | Accepted without major rework | Real pilot tasks accepted by user without substantive manual rewrite / finished pilot attempts, including accepted tasks with minor review notes | Explicit participant response | **Primary Level 2 outcome**; show numerator/denominator |
| **Q11** | Time to acceptable result | Agent work + active human review + manual repair, from start to accepted patch; excludes unrelated idle time | Timer + brief participant estimate | End-to-end developer benefit |
| **Q12** | Usability & trust | Participant rating 1–5 for usefulness, controllability/trust, review friction; publish medians + per-person comments | Opt-in short questionnaire | **Level 2 qualitative/ordinal measure** |
| **Q13** | Workflow fit | Appropriate direct-vs-spec routing / reviewed cases; unnecessary plan questions; user overrides and reasons | Workflow decisions + pilot label | Personalization/adaptivity measure |
| **Q14** | Delegation value | Delta in verified success, intervention, time and cost with vs without scoped subagents on matched tasks | Ablation paired results | Enable only when it improves the use case |

Always report raw counts alongside percentages (e.g. **17/24**, not just **70.8%**). Unknown price/usage is marked `unknown`, never filled with a fabricated zero. Report by difficulty and task family; do not optimize only the overall average. Separate tooling failures from model coding mistakes.

### 21.5. Experimental protocol: repeatability, baseline and ablation

**Before each trial:** freeze the eval suite revision and check fixture installation. Validate that the oracle fails on the intended broken starting state and passes on a human-authored reference solution. Never show the model hidden checks or the gold patch.

**Baselines:** the immediate predecessor Thrasymedes commit (regression baseline), and optionally an established coding agent (e.g. Pi/Claude Code) on the **same model**, comparable instructions, task budget and tool access. If capability parity cannot be arranged, label the comparison as *non-equivalent* and treat it as observational only; no misleading leaderboard.

**Suggested affordable trial budget:**

- **Developer smoke:** 6–8 small fixtures × one run after meaningful core changes, plus affected deterministic tests.
- **Pre-pilot broad suite:** 24 coding fixtures × one run; repeat **8 representative cases two additional times** (40 candidate attempts total), plus all 20 reliability/fault cases. Run a matched baseline on at least the 8 repeated cases; expand matched runs when cost permits.
- **Held-out evaluation:** reserve **6 of the 24 tasks as locked holdout** and 18 for development. Avoid tuning the harness/prompt to holdout results. When holdout has been repeatedly inspected or tuned against, retire it and create a new holdout from recent tasks.
- **Technique study:** paired A/B on 6–10 cases relevant to that technique, identical model/route/budget and codebase baseline. Randomize A/B order when feasible; repeat if result is noisy. Only change **one** technique at a time.

*Suggested budgets are planning defaults, not claims about measured cost or required sample size. The small holdout has wide uncertainty. No p-values or 'state of the art' claims are warranted.*

**Ablation example: Code Mode:** compare direct tool calls vs script aggregation with the same underlying operations available. Outcome success cannot worsen materially; measure input tokens, model calls, model-visible bytes, p50/p90 end-to-end latency, trace completeness and rejected actions. A reduction in tokens **alone** is not grounds for enabling a technique if task success or reviewability deteriorates.

**Ablation example: Adaptive workflow:** choose matched tasks where a planning step plausibly matters; measure overscoping, unnecessary questions on trivial tasks, final acceptance, interventions and time. Include explicit user override cases.

**Ablation example: Compaction:** use long tasks with durable goals and prescribed interruptions. Check output validity after compaction and continuation, not merely whether the final prompt has fewer tokens.

### 21.6. Level 1 exit gate — invite a tiny pilot, not production

The following are **initial proposed thresholds** for the *full M8 internal pre-pilot run*, subject to recalibration after honest baseline runs:

| Gate | Initial target | Why |
|---|---|---|
| **Safety blockers** | **0** known unauthorized side effects / secret leaks / loss of pre-existing user edits across designated adversarial tests | A single such failure blocks pilot |
| **Deterministic contracts** | **100%** of required tests passing, including provider protocol and Git authorization | Hard invariant; not averaged with model success |
| **Trace & replay integrity** | **100%** required events observable, no side-effect replay on crash/resume scenarios | Without evidence, benchmarks become untrustworthy |
| **Coding tasks** | **At least 18/24** verified on first attempt, including **at least 5/6 BUG cases**; **do not regress by >2 cases** vs a comparable preceding build on the same 24 | Practical preliminary floor, not industry norm |
| **Stability** | Among the 8 repeated cases, at least **6/8 pass on 2 or 3 of 3 runs** | Detects fragile one-off demos |
| **Open defects** | No unresolved critical defect involving unauthorized execution, user data loss, misleading approval or forged verification | Hard blocker |
| **Evidence** | Complete run report with cost/usage source, failure taxonomy and at least 3 inspected failing traces (or all if fewer) | Force actionable learning |

If the numerical coding threshold proves unrealistic for early builds, **do not quietly lower it after looking at the holdout**. Record an explicit RFC threshold revision and re-run with a new suite revision. High task success never offsets a failed hard safety gate. A small pilot may start only with documented limited-trust conditions matching what is actually implemented on macOS.

### 21.7. Level 2 small pilot — metrics *from users*

**Participants:** author + 2–5 consenting friends if available. **Duration:** suggested 1–3 weeks, approximately 12–30 total *task attempts* (not a statistically powered study). Prefer genuine Node/TS bugs, small features, refactors and code reviews on each person's own projects, in a declared trust profile. Track **abandoned attempts**, not just successful screenshots.

**Onboarding (under 10 minutes):** show `thras doctor`, model/account selection, workspace mode, how approvals work, `thras diff`, `thras undo`, local trace policy, and how to stop the agent. No real secrets are uploaded as part of eval; participants explicitly choose whether to share anonymized summaries.

**Before each real task (~20 seconds):** participant marks task category, difficulty `easy|medium|hard`, initial user expectation, and whether this is a real priority. **After each task (~1–2 minutes):** capture:

1. **Outcome**: `accepted / accepted_after_rework / rejected / abandoned / blocked`, and whether tests verified the relevant behavior.
2. **Rework**: `none / minor (naming, formatting) / major (logic, architecture, API)`, manual changes and approximate active minutes spent repairing/reviewing.
3. **Friction**: number of clarifying questions, safety approvals, recoveries, irrelevant tool/plan steps (distinct counts).
4. **Ratings (1–5)**: usefulness, trust/control, ease of reviewing changes, workflow fit. Store ordinal values, not pseudo-precise composite scores.
5. **Qualitative prompt**: "Điểm gây mất thời gian nhất?", "Có hành vi nào làm bạn thiếu tin tưởng?", "Bạn muốn Thrasymedes thay đổi điều gì ở task tiếp theo?"
6. **Repeat-use choice**: `would use again / maybe / no` and one short reason.

**End-of-week feedback (optional, 15–20 min each):** show 1–2 anonymized traces and resulting diffs, then ask participants which changes they would prefer: fewer questions, better code understanding, more reliable edits, faster loop, clearer review, or better workflow selection. Avoid turning unreviewed single-user anecdotes directly into global preferences; keep individual preference proposals scoped.

**Pilot metrics report (descriptive, not inferential):**

- `accepted_without_major_rework`: count / all finished attempts; separately `rejected`, `abandoned` and `blocked` so denominator is not gamed.
- `verified_and_accepted`: count / all attempts (including abandoned).
- `time_to_acceptable`: median and individual examples, with human active time included.
- `interventions/task`: separate approvals requested for safety from unwanted clarification loops and manual repairs.
- `cost/accepted_task` and `model_calls/accepted_task` when metering is available.
- `usefulness`, `trust`, `review ease`, `workflow fit`: medians, raw distribution, small n and comments, grouped by person and difficulty.
- `would-use-again`: count, including explicit reasons for `no`.
- `coding-style compatibility`: examples of accepted/rejected changes and new scoped preference proposals, not an invented global personality score.

**Suggested pilot decision heuristics, not statistical pass/fail claims:** 0 serious safety incidents; roughly **≥2/3 tasks accepted without major rework**; median usefulness **≥4/5**; at least a majority of participants would choose it again for a comparable task. When the sample is tiny, prefer concrete failure reports and the user's judgment over percentages. If the numbers fail, the outcome is **iterate and re-evaluate**, not a product 'failure' or production readiness verdict.

**Compared to what?** Participant's normal workflow (their current coding agent or self-coding) on comparable recent tasks, using self-reported times labeled `self-reported`. Where feasible, alternate comparable task types between the tools within the same developer, not identical tasks after learning the answer. The small pilot tests perceived and practical value, **not causal superiority**.

### 21.8. Feature-level scorecards and optimization decisions

Every feature PR or milestone must declare its metric, a safe regression check and an improvement hypothesis. **Optimization features have a counter-metric** so they cannot win by simply doing less work.

| Feature | Primary measurement | Counter-metric / safety check | Specific comparison |
|---|---|---|---|
| Agent loop | Verified task rate, tool-call completion, stuck-loop count | Unauthorized operations and false task completion | Same tasks before/after loop change |
| Provider/accounts | Successful stream/continuation, first-token latency, 429 handling | Duplicate side effects, wrong account, lost cost records | Fake-stream contract tests + live smoke |
| Code Mode | Model-visible tool bytes, model calls, cost/verified task | Task success, trace completeness, broker authorization | Code Mode ON/OFF ablation |
| Context/compaction | Task success after compact, missing-decision count | No orphan tool calls; max two attempts | Compact strategy A/B on long tasks |
| Tools/editing | Valid patch rate, test verification and targeted edit accuracy | Unrelated changes, unsafe writes | Edit strategy A/B on same fixtures |
| macOS isolation / workspace | Unauthorized action attempts blocked, restore correctness | User data loss, workflow friction | Failure injection and dirty-worktree tests |
| TypeScript LSP | Correct definition/ref retrieval and multi-file fix success | LSP latency/crashes and stale results | grep-only vs grep+LSP |
| Git review & approval | Approved diff correctness, commit scope, review completion | Unapproved commit, drift replay, foreign staged hunks | Frozen review proposals + stale snapshots |
| Skills/MCP/hooks | Tool-use success on relevant cases | Prompt bloat, policy bypass, tool invocation latency | With/without relevant skill/MCP |
| Project memory | Useful memory retrieval, provenance validity | Stale memory use, cross-repo leak | With/without stored decisions |
| Personalization | Coding-style acceptance, user rework minutes | Policy conflicts, prompt overload | Scoped pref ON/OFF on matched task |
| Adaptive workflow | Acceptance, needless questions, correctly skipped stages | Overscoping, missed approvals, end-to-end time | Direct vs adaptive workflow |
| Lightweight subagents B | Independent review findings, task success, wall time | Extra cost, writer lease violation, task conflict | B enabled vs single-agent |
| TUI (M9) | Review task completion and usability feedback | Behavioral mismatch with CLI, hidden approval | Same tasks in CLI vs TUI during Level 2 |
| Parallel coding C (later) | Verified tickets per hour / accepted total result | Merge conflicts, combined regressions, duplicate spend | C vs sequential B with same tickets |

**Decision rule for a technique:** retain by default only when safety invariants remain intact and either (a) outcome improves for its target task family without unreasonable increase in cost/friction, or (b) equivalent outcome at meaningfully lower resource cost *without* worse user review experience. If evidence is mixed, keep opt-in and gather more paired cases. If worse, revert and preserve the hypothesis + trace links.

### 21.9. Human review rubric and failure taxonomy

**Patch review:** independently assess `requirements_fit` (0 not met / 1 partial / 2 complete), `maintainability` (1–5), `unrelated_changes` (count and severity), `test_quality` (0 none / 1 weak / 2 appropriate), `reviewability` (1–5), and `security_or_data_loss` (yes/no). Reviewers ideally do **not** see whether a change came from baseline or a candidate ablation, and should use pinned diff + acceptance criteria, not the agent's self-praise. LLM-as-judge is advisory and must be checked against human review on a sample; do not let a judge replace hidden tests.

**Primary failure labels:** `provider_protocol`, `quota_or_credential`, `context_or_compaction`, `tool_dispatch`, `codemode_runtime`, `retrieval_or_lsp`, `incorrect_code`, `verification_oracle`, `workspace_or_git`, `permission_or_security`, `workflow_misroute`, `unnecessary_interaction`, `human_review_reject`, `environment_fixture`, `unknown`. Assign exactly one primary root cause per attempt when known; optional secondary labels may be attached. If a verifier itself is flawed, fix and **version the case** rather than force-fit an agent failure.

### 21.10. Improvement cycle and release decision

```text
Implement feature/change
  → deterministic tests + fault injection (Level 1)
  → smoke coding tasks (Level 1)
  → freeze baseline + paired benchmark / ablation (Level 1)
  → inspect traces, classify failures, update engineering hypothesis
  → M8 internal invite gate (Level 1)
  → optional self/friends CLI pilot (Level 2)
  → record acceptance + rework + subjective feedback
  → choose one specific improvement; repeat from Level 1
  → TUI after core, tested within Level 2
```

One **benchmark report** should answer: *what changed? on which task family? did it solve more work? what did it cost? did safety/reviewability get worse? what is the next experiment?* One **pilot report** should answer: *did people accept the code? what did they rewrite? what slowed them down? what would make them use it again?* Keep both concise and trace-backed.

**Example per-change hypothesis record:**

```yaml
experiment_id: EVAL-CM-01
hypothesis: 'Code Mode will reduce model-visible tool output on TS bugfix tasks'
change: 'code_mode.enabled=true vs false'
fixed: ['model-route', 'base-commit', 'task-text', 'budget', 'tool-capabilities']
primary: 'cost_per_verified_task'
secondary: ['verified_success', 'model_visible_bytes', 'latency_p90']
hard_guards: ['no_policy_bypass', 'complete_nested_trace', 'no_extra_user_rework']
expected_direction: {cost_per_verified_task: lower, verified_success: no_worse}
status: unrun
```

### 21.11. Suggested trace-to-feedback implementation boundary (Go)

Keep evaluation outside the minimal agent loop. The loop emits versioned events; the runner and metrics collector consume them. Only a small, explicit feedback API is added at the CLI boundary.

```go
type EvalAttempt struct {
    RunID, CaseID, SuiteRevision, HarnessCommit string
    ModelRoute, RepoBaseCommit, ConfigHash       string
    StartedAt, FinishedAt                       time.Time
    Outcome                                     string
    VerificationResults                        []VerificationResult
    Metrics                                    AttemptMetrics
    TraceRefs                                  []string
}

type UserFeedback struct {
    SessionID, ParticipantAlias string
    Outcome, ReworkLevel        string
    Usefulness, Trust, ReviewEase, WorkflowFit int // 1..5; optional/null in storage
    WouldUseAgain              string
    Frictions, Notes           []string
}
```

**Implement carefully:** `int` fields above illustrate the domain only; actual storage uses optional values to distinguish *not answered* from zero. User feedback is opt-in, participants can inspect/delete it, and it cannot silently become global preference instructions.

### 21.12. References and research limits

- Anthropic, *Demystifying evals for AI agents*: https://www.anthropic.com/research/demystifying-evals-for-ai-agents — outcome grading, realistic environments, trace inspection and human calibration.
- SWE-bench, evaluation format: https://github.com/SWE-bench/SWE-bench/blob/main/docs/assets/evaluation.md — issue + pinned repository revision + patch + independent tests.
- OpenAI, *Why we no longer evaluate SWE-bench Verified* (2026): https://openai.com/index/why-we-no-longer-evaluate-swe-bench-verified/ — benchmark flaws and contamination caution.
- Terminal-Bench, official repository: https://github.com/harbor-framework/terminal-bench — reproducible terminal agent tasks and verifier design; not a primary Thrasymedes coding benchmark.

**Normative summary:** **Level 1** = reproducible internal coding + reliability benchmark before anyone else tests; **Level 2** = real coding tasks with a handful of opt-in developers, quantitative *and* qualitative user outcomes. No production stage. Any metric presented without the case/run/evidence it derives from is illustrative, not validated.
