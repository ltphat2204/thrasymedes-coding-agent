# M7 — Lightweight coding delegation

Status: ready-for-agent · Version: 1.0 · Implementation and acceptance evidence pending

[Milestone](../../docs/milestones/0008-lightweight-delegation.md) · [PR-08](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements) · [SR-08](../../docs/spec/0001-go-coding-harness/srs.md#sr-08) · [ATS M7](../../docs/spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b) · [ADR-0006](../../docs/adr/0006-stage-coding-delegation.md) · [Glossary](../../GLOSSARY.md)

## Problem Statement

As a developer, I can ask Thrasymedes to investigate, edit, and review code, but doing all of it in one conversation makes independent investigations serial and gives a reviewer the wrong context. Starting separate runs myself makes it harder to keep their permissions, edits, and usage straight. I need to delegate bounded pieces of a coding task without losing control of my checkout, approvals, or costs.

## Solution

Opt into delegation on a one-shot CLI task. The parent can run independent read-only work concurrently or hand a bounded edit to one writer. Each child starts a fresh session on the same model route and returns a short result linked to its evidence. Writers need the same individual edit approvals as the parent; their changes remain attributed to the session that made them. The developer can inspect what ran, what it cost when known, and what is uncertain after a stop or crash.

## User Stories

1. As a developer, I want to enable delegation for one task explicitly, so that ordinary runs do not use additional sessions or provider requests.
2. As a developer, I want two independent code inspections to run concurrently, so that neither waits for the other's answer.
3. As a developer, I want each child to receive only its assignment and selected context, so that it does not inherit an unrelated conversation.
4. As a developer, I want a bounded child result with evidence references, so that the parent does not have to consume an entire second transcript.
5. As a developer, I want child capabilities to be no broader than the parent's permissions, so that delegation cannot create a different route to a restricted action.
6. As a developer, I want the same restrictions inside Code Mode, so that using a script cannot turn a read-only task into a write.
7. As a developer, I want live explorers to wait behind a writer, so that one run does not inspect another run's partially applied changes.
8. As a developer, I want an exclusive writer lease held for the entire writer run, so that a second Thrasymedes invocation cannot interleave an edit, check, undo, or other workspace mutation.
9. As a developer, I want a writing child restricted to named files, so that an assignment cannot change unrelated code.
10. As a developer, I want each child edit presented for its own approval, so that enabling delegation or approving an earlier edit is never blanket consent.
11. As a developer, I want sensitive changes to use the parent's existing human gate, so that splitting work does not lower the workflow's safety posture.
12. As a developer, I want edits attributed to the child that applied them, so that diffs, review, restore where supported, and Git proposals use the actual change record.
13. As a developer, I want fresh review of a completed writer child's pinned patch and requirements, so that prior reasoning cannot bias review and live workspace changes cannot change the evidence seen by the reviewer.
14. As a developer, I want spec compliance and code quality reported separately, so that good style does not conceal unmet requirements.
15. As a developer, I want historical check receipts labeled as such, so that I do not mistake a passing check on a different checkout state for verification of the reviewed patch.
16. As a developer, I want limits on the number and lifetime of child runs, so that a model cannot keep spawning work or waiting indefinitely.
17. As a developer, I want cancellation to reach active and waiting children, so that stopping the parent stops outstanding work without pretending that applied edits were rolled back.
18. As a developer, I want to inspect child sessions after a crash, so that I can distinguish completed work from interrupted work and edits with unknown outcomes.
19. As a developer, I want interrupted work never replayed automatically, so that resuming the parent cannot repeat a side effect.
20. As a developer, I want child requests on the parent's pinned provider, account, and model, so that delegation cannot switch where context is sent or where usage is charged.
21. As a developer, I want per-child and rolled-up usage with missing usage and prices marked unknown, so that the totals do not understate spend or count requests twice.
22. As a maintainer, I want repeatable CLI evidence on pinned TypeScript repositories with an independent verifier, so that parallelism, write exclusion, and review are demonstrated before M7 is accepted.

## Implementation Decisions

- **Entry and scheduling:** `thras run --delegate` opts one task in; `thras delegate status SESSION_ID` reads recorded status and evidence without making provider requests or granting permission. Use the same Go agent loop for parent and fresh child sessions. The parent waits for a foreground batch of read-only children or one writer, then receives bounded results. No mixed read/write batch, detached execution, or child-of-child dispatch. Keep `chat`, normal `resume`, and automatic M6 workflows unchanged; a child is not a resumable top-level task.
- **Scope:** The Tool Broker intersects parent scope, task policy, and child mode at dispatch, including nested Code Mode calls and unadvertised calls. Explorers read workspace files. Writers can read authorized files but can only edit workspace-relative files named in the request; existing path and stale-edit checks still apply. Each edit needs a fresh individual approval, labeled as the child's action. Noninteractive execution cannot grant it. Sensitive edits are refused in the child and use the parent's normal workflow gate instead. Reviewers use only pinned inputs. Enable Code Mode only under its existing isolation check and enforce the same role limits inside it. Children cannot run project checks, launch language servers, use MCP or fetch docs, or perform Git actions.
- **Leases:** Coordinate by checkout identity across Thrasymedes processes, not by session ID. Live explorers share a read lease. A writer waits for an exclusive lease and holds it for the full child run, not just during file writes. Other in-harness mutations in that checkout must respect that lease; the parent does not issue new actions while the batch is running. A fresh reviewer can proceed without a live read lease once its evidence is pinned. A lease is not a sandbox or an approval and does not protect against external processes. Waiting is cancellable and counts toward the child's deadline.
- **Ownership and review:** Keep edits and checkpoints in the writing child's journal; link them rather than copying or aggregating them. A delegated reviewer uses the M6 fresh review path only for a completed writer child of the same parent run. Supply the pinned attributable patch, spec or ticket, project standards, acceptance criteria when available, and verification evidence; omit the implementation transcript and approvals. Refuse incomplete or ambiguously attributed changes. Keep the existing manual `thras review run` for other completed sessions. Findings remain advisory and separate by axis; commit proposals, if any, target the owning child and retain M6 approval and drift protections.
- **Limits and attribution:** Fixed M7 maxima: two active readers, four admitted child runs per opted-in task, and three model requests, six tool calls (including nested calls), and 45 seconds per child. Lease waiting is inside the deadline. Use the exact parent provider, account, and model, and do not exceed its input ceiling. Apply a smaller child output cap where the provider supports it; on the ChatGPT plan route label the output limit as local, not provider-enforced. Record provider-reported usage by request and session, roll it up without double-counting, and distinguish missing usage from zero. Monetary cost is unknown without relevant usage and trustworthy versioned pricing; do not add a pricing service.
- **Persistence and stop:** Record parent and child lineage, requested scope, admission and outcome, and trace/evidence references. A parent cancellation reaches queued and active children; release leases on termination. Preserve completed edits and their approval records. After a crash, report an unfinished child as interrupted and any started edit without a result as an unknown tool outcome. Do not restart the child, replay its calls, or treat inspection as rollback or approval.

## Testing Decisions

- **Primary seam:** Drive the production CLI, app, agent loop, broker, and session journals with the existing scripted-provider transport. Verify public CLI results, provider requests, independently observed workspace/Git state, and durable evidence. Use synchronized requests or observable ordering for concurrency tests, not timing thresholds for declaring overlap. Reuse the existing broker and Code Mode isolation fixture pattern for cases that need a verified worker. Avoid assertions on private scheduling structures.
- **M7-AC-01–03:** Check opt-in and caps, two truly overlapping explorers with fresh prompts, and refusal of forbidden direct and nested tools without side effects. Exercise a delegated writer with separately approved edits, refused out-of-scope or sensitive edits, and a separate CLI invocation waiting on the same checkout. Verify the writer's changes are not part of the parent's diff and that read-only work leaves files and Git metadata unchanged.
- **M7-AC-04–05:** Cancel a running child and a lease waiter; interrupt an approved action after its start but before its result is durable. Reopen locally and prove there is no replay. Verify parent/child evidence references and per-route usage rollup, including missing usage and pricing. Prove the reviewer sees pinned inputs but no implementation transcript and returns both advisory findings tied to the recorded fingerprint.
- **M7-AC-06:** Use real disposable TypeScript repositories pinned to exact commits. Record the starting state, independent verification of results, elapsed time and overlap, lease and tool outcomes, changed paths, review fingerprint, reported usage and cost status, deterministic tests, and a failure review. Prior art: [M4 TypeScript gate](../../evals/ts-01/README.md), [M3 crash/resume evidence](../../evals/bug-04/m3-evidence.md), and [M6 workflow gate](../../evals/m6/README.md). A live provider run or comparative benchmark is not required for M7 signoff.

## Out of Scope

Automatic delegation in chat or M6 workflows; recursive children; concurrent writers across a coordinated set of worktrees; detached jobs, automatic resume, or automatic rollback; a new provider pricing service; child-run tests, language servers, MCP, docs fetch, or Git actions; general research or browsing; integration queues; TUI; M8 comparative benchmarking.

## Further Notes

Build on the existing private session journals, the workspace mutation lock, the Tool Broker, and the production M6 pinned reviewer. The M7 gate demonstrates the feature and its boundaries, not performance gains over a sequential baseline. No acceptance result is implied by this spec.
