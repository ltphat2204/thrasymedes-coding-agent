# M6 — Workflow and Git approval evidence

**Status:** The scripted acceptance run and independent Git verifier passed. M6 is not signed off: adaptive planning remains pending. The approved PR scope is now a manual handoff; the CLI cannot create a PR.

Sources: [milestone](../../docs/milestones/0007-workflow-and-git-approvals.md), [M6 acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals), [ADR-0013](../../docs/adr/0013-enforce-git-approvals-from-task-start.md).

## Reproduce

On macOS with cgo, Go 1.25+, Git, and Node.js, run from the repository root:

```sh
go vet ./...
go test -count=1 ./...
go test ./cmd/thras -run '^TestM6TwoTicketIndependentGate$' -count=1 -v
go test ./internal/app ./cmd/thras -run 'TestPush|TestM6PRPreparation|TestGHAdapter' -count=1 -v
```

The CLI test creates two dependent tickets and a disposable dirty Git checkout. Its scripted provider makes no external model calls. [The verifier](verify.mjs) runs as a separate Node process outside the candidate checkout, without provider credentials. It checks Git history and the index directly, not the agent's output. Push uses a local Git HTTP fixture; PR tests use controlled GitHub API responses. These commands do not contact GitHub, publish a branch, or open a PR. An environment that skips the independent verifier or macOS nested Code Mode checks is not evidence for those paths.

## Captured run

- Full-suite revision: `906d93381c77b04bd2a05f5a6a675adbab95d53d`. `go vet ./...` and `go test -count=1 ./...` passed (331 tests). The timed fixture run below used `21f584a657e86b1dcc981acfeac83d289fa5f918`, whose runtime code is identical.
- macOS arm64, Go `1.25.5`, Node `26.9.0`, Apple Git `2.50.1`. The opt-in historical TS-01 external-toolchain gate was not part of M6 evidence.
- Independently verified elapsed time: **5.332 s**, seven provider requests. Workflow `fbb39cf7b6d2f5f903d9a137e3b7ef11`.
- First implementation → fresh review (write refused) → QA wait `fbb39cf7b6d2f5f903d9a137e3b7ef11:4` → commit wait `52fff70f6b2ba8bc0fb13412af99fee7:14`. Restart, a standalone child resume, and an unrelated commit did not start the next writer. Explicit approval published the first commit.
- Fresh dependent implementation received the handoff → fresh review → QA wait `fbb39cf7b6d2f5f903d9a137e3b7ef11:11` → commit wait `05aca94bf707529d7c73ea2f141cc0ba:15` → explicit commit approval → completion. Both edits had ordinary edit approval; QA did not authorize either commit.
- Git history: `56947b441bb25d9907e678fb93387e4a3e8f1a5f` → `19fa721ac21b4cc325c74c7f5ea9c6da6ad8d620` → `5481dd745b6acc75ed457833b0e8836d994c9b5a`. Each commit changed only `work.txt`. The independent verifier confirmed `staged.txt`, `unstaged.txt`, and `untracked.txt` retained their separate user states. No model-requested project check ran in the Git checkout; this independent verification is not a claim that a project check ran against either exact candidate tree.

## Traceability

| Acceptance | Retained check |
|---|---|
| M6-AC-01 | [Workflow selection tests](../../cmd/thras/workflow_test.go), [compaction regression](../../cmd/thras/compact_test.go), [direct override and edit-specific escalation](../../cmd/thras/m6_escalation_test.go). |
| M6-AC-02 | [Independent ticket fixture](../../cmd/thras/m6_gate_test.go), [plain and read-only Git tickets](../../cmd/thras/ticket_workflow_test.go), [fresh pinned review](../../cmd/thras/m6_pinned_review_test.go). |
| M6-AC-03 | [Durable alignment and explicit decisions](../../cmd/thras/m6_alignment_test.go), [expiry and non-replay](../../internal/session/gate_test.go), [actual subprocess interruption after commit publication](../../cmd/thras/m6_commit_test.go). |
| M6-AC-04 | [Commit attribution, stale state, helper refusal, and preserved user work](../../cmd/thras/m6_commit_test.go), [independent Git verifier](verify.mjs). |
| M6-AC-05 | [Startup refusal and launch/connection markers](../../cmd/thras/m6_git_boundary_test.go), [direct and managed-worktree nested refusal](../../cmd/thras/lsp_codemode_test.go), [nested sensitive edit](../../cmd/thras/m6_escalation_codemode_test.go). |
| M6-AC-06 | [Controlled Git HTTP push](../../internal/app/push_test.go), [manual PR handoff, including retired approvals](../../cmd/thras/pull_request_test.go), [read-only GitHub API query](../../internal/app/pull_request_gh_test.go). |
| M6-AC-07 | [Scripted CLI fixture](../../cmd/thras/m6_gate_test.go), independent verifier and the captured run above. |

## Failure review and remaining limitations

- An initial implementation let the child session resume outside its QA workflow and let a posture label substitute for an edit-specific approval. The child is now bound to its owning workflow; escalation pins the exact proposed edit fingerprint and never substitutes for the ordinary edit prompt. Regression tests cover both failures.
- Alignment and escalation execute automatically. The multi-ticket engine requires an explicit manifest; if adaptive routing selects tickets on an ordinary request, it now stops rather than silently running a direct edit. Investigation and specification are selected and recorded but not independently orchestrated by ordinary `run`; a single-task review can be started explicitly. The scripted fixture verifies the explicit workflow, not automatic planning from a free-form feature request.
- GitHub PR creation accepts branch names, not an atomic expected-head condition. The earlier implementation could detect a concurrent drift only after making a remote write. The approved scope now removes the mutation. `thras pr prepare` reads published refs and presents the observed head and draft for manual use. Legacy `pr create` refuses the remote write even with an old approval; operators must check GitHub before reusing details from an unknown prior outcome.
