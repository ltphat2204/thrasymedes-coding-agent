# M6 — Adaptive workflow and Git approvals

Status: ready-for-agent · Version: 1.0 · Implementation and acceptance evidence pending

[Milestone](../../docs/milestones/0007-workflow-and-git-approvals.md) · [PR-07](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements) · [SR-07](../../docs/spec/0001-go-coding-harness/srs.md#sr-07) · [ATS M6](../../docs/spec/0001-go-coding-harness/ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals) · [ADR-0013](../../docs/adr/0013-enforce-git-approvals-from-task-start.md)

## Problem Statement

A developer should not have to choose an operating mode for every request. A small fix should go straight to coding; a feature that spans sessions needs explicit dependencies, fresh review, and reliable handoffs. In a dirty Git checkout, the developer also needs to know that Thrasymedes will commit only the work they reviewed, will not publish it by accident, and will not treat a restart or an approved project tool as permission to bypass a Git decision.

## Solution

Make adaptive workflow the engine default and explain the selected phases and separate execution posture. Keep the direct path for small changes. For larger work, run one ready ticket at a time, verify and review it in separate contexts, and carry evidence forward through handoffs. In a Git-backed workflow, a reviewed, edited ticket needs its own explicitly approved commit before the next ticket can write. Commit, push, and pull request creation are separate proposals. Durable human gates can be inspected and resolved in a different invocation; neither an unattended wait nor an unknown action is permission to continue.

## User Stories

1. As a developer, I want a typo fix to stay direct without a workflow flag, so that I do not have to manage a planning process for small edits.
2. As a developer, I want an ordinary unclassified request to start as a single work unit when there is no reason to block, so that uncertain routing does not always trigger an interview.
3. As a developer, I want larger or ambiguous work to select the phases it actually needs, so that unresolved decisions are dealt with before implementation.
4. As a developer, I want an execution posture separate from those phases, so that a short but risky task still receives the right safeguards.
5. As a developer, I want a direct override for optional phases, so that I can skip unnecessary process without disabling safeguards.
6. As a developer, I want structured, active M5 preferences to inform routing, so that choices I deliberately saved have predictable effects.
7. As a developer, I want free-form, conflicting, and inapplicable preferences excluded from routing, so that prose cannot silently change engine behavior.
8. As a developer, I want to inspect the chosen phases, posture, and reasons without inference, so that I can understand a run after restart or compaction.
9. As a developer, I want tickets to state their dependencies and acceptance criteria, so that incomplete prerequisites prevent premature work.
10. As a developer, I want each ticket to start in a fresh session, so that previous deliberation does not take up its working context.
11. As a developer, I want a handoff to carry decisions and verification evidence but not approvals, so that a new ticket inherits useful facts without inheriting authority.
12. As a developer, I want a fresh reviewer to receive the pinned changes, spec, standards, and check evidence without the implementation transcript, so that the review is independent.
13. As a developer, I want the reviewer to be read-only even through nested tools, so that review does not create unreviewed edits.
14. As a developer, I want spec compliance and code quality reported separately, so that a good implementation style cannot conceal a missing requirement.
15. As a developer, I want to inspect and decide alignment and QA gates in another invocation, so that I can stop without losing the pending decision.
16. As an automation operator, I want an unattended gate to exit with `WAITING_APPROVAL`, code `3`, an ID and a fingerprint, so that I can distinguish a wait from failure without leaving a process running.
17. As a developer, I want a matching explicit decision required to advance a gate, so that inspecting or resuming it never implies consent.
18. As a developer, I want an unknown action outcome reported without automatic retry, so that an interruption does not duplicate a side effect.
19. As a developer, I want each reviewed ticket to have its own commit, so that even tickets which edit the same file have separately reviewable history.
20. As a developer, I want a later writer to wait for an edited ticket's commit, so that it cannot invalidate the earlier ticket's approved changes. I want to be able to pause or stop instead of being forced to commit.
21. As a developer, I want read-only tickets and plain-directory workflows to have no Git commit gate, so that they do not wait for a commit they cannot make.
22. As a developer, I want unrelated staged, unstaged, and untracked work preserved, so that I can accept a ticket commit while keeping my work in progress.
23. As a developer, I want overlapping user edits, unknown changes, or stale Git state to invalidate the proposal, so that I never approve one patch and commit another.
24. As a developer, I want historical check results distinguished from verification of the exact candidate tree, so that I do not mistake a passing dirty-checkout test for a verified commit.
25. As a developer, I want Git protection from the start of both direct and managed-worktree tasks, so that an operation cannot bypass review while the task is preparing a proposal.
26. As a developer, I want an explanation when an unconfined project check, language server, or MCP tool is unavailable, so that I can verify independently without granting broader authority to the agent.
27. As a developer, I want the exact destination and full outgoing commit list before I approve a push, so that I can publish several ticket commits without unintentionally publishing unrelated work.
28. As a developer, I want a separate approval showing the GitHub PR target, head commit, title and body, so that an approved push cannot also open a PR.
29. As a maintainer, I want independently verified CLI evidence and a documented failure review, so that M6 closes on demonstrated behavior, not implementation claims.

## Implementation Decisions

- **Selection:** The adaptive workflow is implicit. The selector is deterministic and has no provider dependency. It consumes the active structured workflow choices in the resolved M5 snapshot alongside task signals; preference prose is advisory only. Persist the selected phases, `focused`, `standard` or `controlled` posture, reasons, preference inputs, and override. A direct override changes optional phases only; it cannot lower enforced posture or suppress a mandatory gate. If new risk requires escalation, enforce it before further sensitive changes.
- **Work units:** Maintain a local ticket dependency graph and dispatch one ready ticket at a time. Use the existing Go agent loop in fresh implementation and broker-enforced read-only review sessions. Transfer only relevant spec and ticket references, checks, reviewed changes, and handoff evidence. Do not copy the prior transcript or transfer approvals. The review has separate spec-compliance and code-quality findings; model findings do not replace checks or human acceptance.
- **Durable decisions:** Persist alignment, QA, and Git gates with stable IDs, action fingerprints, workspace/task identity, and any expiry. A noninteractive wait returns `WAITING_APPROVAL` and exit code `3`. Inspection and plain resume never approve. Bind the explicit decision to the shown fingerprint, then revalidate before advancing. Reject stale, expired, or cross-action approval; record start and outcome separately and never replay an unknown action. Ordinary edit and project-check prompts retain their existing per-call semantics.
- **Ticket boundary:** A Git-backed ticket with edits that passed review needs its own approved commit before the next ticket may write in that workspace. Never aggregate ticket sessions into a feature commit and never commit automatically. The developer may pause or stop instead. If the workflow has no tickets, review the single task's attributable changes.
- **Local Git:** Base the proposal on completed approved edits in the owning session. Bind the exact review, patch, tree, checkout identity, base commit, branch, index state, message, verification evidence, and expiry. Refuse mixed affected paths, unknown or ambiguous attribution, or drift. Preserve unrelated staged, unstaged, and untracked work. Say when no check ran; historical checkout checks do not establish that the exact candidate tree passed. Approval does not change that distinction.
- **Tool Broker:** Enforce the Git boundary before the first model tool in any Git-backed task. Enforce it on direct and nested calls regardless of phase override. An MCP inventory grant and an ordinary project-check approval do not establish confinement. Refuse model-initiated capabilities when confinement cannot be verified before launch or connection; preserve brokered reads and edits and explain how the developer can verify independently. Plain directories preserve existing tool behavior and cannot make Git proposals.
- **Remote Git:** Support ordinary non-force GitHub HTTPS branch pushes and GitHub PR creation through `gh`. Pin the push destination and full outgoing set; refuse unrelated unreviewed commits and require a new proposal if the set or destination drifts. Pin the PR repository, base and head branches, head commit, title, and body; revalidate the target before any remote write. Push and PR each get their own approval. Neither follows implicitly from another action. Arbitrary transports, helpers, or shell execution are not introduced.

## Testing Decisions

- **Primary seam:** Drive the real CLI with the existing scripted-provider pattern and a disposable Git checkout. Assert observable behavior: CLI status, saved decisions after restart, requests delivered to a fresh session, independent file and Git ref/index checks, and whether an action launched or changed state. Do not assert private state layout or the exact implementation command sequence.
- **Routing and workflow (M6-AC-01–03):** Cover a default direct request, preference scope and restart/compaction, an explicit safety escalation, a two-ticket change that edits one file twice, separate reviewer axes and a denied reviewer write, a blocked next writer, and durable gate rejection/resume. Interrupt a side-effecting action after start to prove that no replay occurs.
- **Git and policy (M6-AC-04–06):** Use real disposable local repositories for distinct commits, unrelated staged/unstaged/untracked updates, overlap, stale patch/base/branch/index, and checkout-versus-tree check evidence. Use controlled tool processes and MCP servers to observe refusal before launch or connection in both checkout modes, while plain-directory behaviors still work. Use controlled remote fixtures for exact push/PR approvals, drift, unreviewed outgoing commits, and absence of implicit actions. No live push or PR.
- **Exit (M6-AC-07):** A scripted end-to-end coding fixture must pass an independent verifier. Capture elapsed time, decisions, gate and tool outcomes, paths and commit IDs, deterministic suite results, and a failure review. The prior art is the [M3 crash/resume fixture](../../evals/bug-04/m3-evidence.md), the [M4 TypeScript gate](../../evals/ts-01/README.md), and the [M5 scripted CLI exit gate](../../evals/m5/README.md). M6 is not verified until its evidence is recorded.

## Out of Scope

M7 delegation and M10+ parallel writers; external issue trackers; automatic preference learning or approval; feature-wide aggregate commits; arbitrary shell, force or destructive Git actions; non-GitHub forges and custom transports; the full-screen TUI; live provider or remote publishing as a condition of M6 acceptance.

## Further Notes

The current code already has scoped M5 preferences, M3 handoffs, private session journals, M4 workspace attribution, and brokered tool approvals. Reuse those boundaries rather than forking the agent loop or treating the working tree as the agent-only diff. The new restriction may remove previously available unsandboxed tools in Git-backed tasks; the milestone requires an explicit refusal rather than a silent fallback. The existing M5 evidence remains valid for the behavior and revision it tested.
