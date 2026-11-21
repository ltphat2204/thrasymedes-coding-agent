# M4 — macOS/Node coding intelligence and safe workspace

Status: resolved · [Verified M4 exit gate](../../evals/ts-01/m4-evidence.md) · Tested implementation `0a578e7`, evidence `20de15e`

Version: 0.1 · [Milestone](../../docs/milestones/0005-code-intelligence-and-workspace.md) · [Acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m4--macosnode-coding-intelligence-and-safe-workspace) · [SR-05](../../docs/spec/0001-go-coding-harness/srs.md#sr-05) · [ADR-0004](../../docs/adr/0004-use-hybrid-workspaces.md) · [ADR-0011](../../docs/adr/0011-attribute-workspace-changes-to-completed-edits.md) · [Glossary](../../GLOSSARY.md)

## Problem Statement

As a developer, I want to use Thrasymedes in a checkout where I already have work in progress. I need to see what the agent changed without mistaking my staged or unstaged work for its patch. If I undo an edit, the CLI must not overwrite changes I made afterward. If the CLI crashes during a write, I need to know what to inspect, not have Thrasymedes guess or repeat it. For larger tasks, I want an explicit separate checkout without copying local secrets, dependencies, or unfinished work. In a Node monorepo, I want the agent to follow TypeScript references across packages without silently installing anything or starting workspace code without my consent.

## Solution

Keep direct mode as the default. Give every completed, approved edit a workspace checkpoint and show a session-scoped agent-only diff separately from live Git status. Let the developer undo one matching direct-mode checkpoint at a time, without touching the index. Report ambiguous changes and unknown outcomes rather than treating them as agent changes. Offer an explicit managed worktree from the current commit, retain it for review, and bind resume to that checkout.

Discover npm and pnpm workspace metadata without executing it. Use an installed `typescript-language-server` only when the developer opts in for the invocation. Expose bounded TypeScript and JavaScript navigation and diagnostics through the CLI and direct Tool Broker calls. Prove the cross-package workflow through the real CLI on a pinned TS-01 fixture with an independent verifier.

## User Stories

1. As a developer, I want ordinary coding to default to direct mode, so that I can keep my existing workflow without creating a branch or checkout for every task.
2. As a developer working outside Git, I want direct mode to continue working in a plain directory, so that basic coding does not require initialization or a commit.
3. As a developer with staged changes, I want agent edits to leave the index intact, so that I decide what to stage and commit.
4. As a developer with unstaged changes, I want edit approval to be based on the actual current file, so that the agent cannot silently apply a stale proposal.
5. As a developer with untracked files, I want review and undo to leave unrelated files alone, so that my local drafts and artifacts remain intact.
6. As a developer, I want live Git status, so that I can inspect the actual checkout without confusing it with a session's patch.
7. As a developer, I want to request the agent-only diff by session ID, so that I can review that session's completed edits without asking the model to summarize them.
8. As a developer, I want pre-existing changes in a file the agent edits excluded from its diff, so that my dirty baseline is not attributed to the agent.
9. As a developer, I want my later edit to another line in the same file excluded from the agent-only diff, so that I can keep working after the agent finishes.
10. As a developer, I want intervening changes that make attribution ambiguous to be reported separately, so that a patch never assigns those changes to the wrong actor.
11. As a developer using Code Mode, I want its individually approved edits represented in review and checkpoints, so that a failed script does not hide edits that landed.
12. As a developer, I want project-check side effects excluded from agent-only review and undo, so that the CLI does not claim ownership of generated artifacts or unrelated mutations.
13. As a developer, I want to list checkpoints in the owning session, so that I can identify the exact edit I intend to undo without exposing file contents in the listing.
14. As a developer, I want to undo the newest unreverted checkpoint for a file by ID, so that I can undo the last agent edit without resetting the checkout.
15. As a developer, I want a successful undo to restore the exact prior bytes and mode, so that my pre-edit work and permissions are preserved.
16. As a developer, I want undo to refuse if I changed the file afterward, even on a different line, so that a restore cannot erase my work.
17. As a developer, I want undo to refuse an older, foreign, missing, or unsafe checkpoint, so that it does not restore the wrong version or write to the wrong checkout.
18. As a developer whose CLI stopped during an edit, I want it to identify the affected path as unknown, so that I can inspect what happened rather than trust a guess based on current bytes.
19. As a developer whose CLI stopped during an undo, I want that restore reported as unknown and never retried automatically, so that I stay in control of recovery.
20. As a developer running two Thrasymedes invocations, I want their mutations serialized within the same workspace, so that separate sessions do not write over each other while publishing edits or restorations.
21. As a developer, I want raw checkpoint snapshots kept private and out of model context and evidence lookup, so that recovery does not broaden what the provider can see.
22. As a developer tackling a broader task, I want to explicitly select a managed worktree, so that I can isolate the task from my existing checkout.
23. As a developer, I want that worktree to start at the current commit on its own branch, so that I know the starting point and leave my source branch unchanged.
24. As a developer, I want no local ignored secrets, installed dependencies, or uncommitted files carried into the managed worktree, so that setup stays deliberate.
25. As a developer, I want managed creation to avoid checkout hooks, external filters, and submodule setup, so that creating isolation does not run repository code.
26. As a developer, I want the CLI to show the worktree path and retain it on exit, so that I can inspect changes and resume later.
27. As a developer resuming a managed session, I want it to reopen only from the recorded checkout, so that a moved, missing, or replaced directory never redirects work to the source checkout.
28. As a developer, I want linked checkouts not created or verified by Thrasymedes to remain unsupported, so that accepting managed worktrees does not give file tools access to Git metadata or arbitrary directories.
29. As a developer in an npm or pnpm workspace, I want to see member packages, lockfiles, TypeScript configs, and script names, so that I can understand the project without running or installing anything.
30. As a developer, I want discovery to remain separate from project-check approval, so that finding a member's script does not let the model execute it.
31. As a developer, I want to opt into the installed TypeScript server each invocation, so that a repository or saved session cannot authorize toolchain launch on my behalf.
32. As a developer, I want ordinary file tools available if LSP is off or unavailable, so that the missing toolchain doesn't block unrelated coding.
33. As a developer investigating TypeScript or JavaScript, I want definitions and references across package boundaries, so that I can change an exported symbol without missing callers.
34. As a developer, I want hover and document symbols, so that I can inspect a symbol's type and understand a file without searching its full contents.
35. As a developer, I want workspace symbols, so that I can find declarations without knowing which package owns them.
36. As a developer, I want diagnostics for the current workspace files, so that I can distinguish actual problems from constraints guessed by the model.
37. As a developer, I want those operations through the CLI and direct broker tools, but not through Code Mode in M4, so that navigation does not broaden nested execution authority.
38. As a developer, I want LSP requests bounded and cancellable and the child process cleaned up, so that a slow or broken server does not leave the CLI or a process running indefinitely.
39. As a developer, I want server output scoped to the selected checkout and provider credentials withheld from the process, so that navigation doesn't grant access to unrelated files or accounts.
40. As a maintainer, I want a pinned cross-package rename with independent verification, so that I can tell whether the real language server, CLI, approvals, and final patch work together.
41. As a maintainer, I want fixture versions, measurements and a failure review recorded, so that I can distinguish design readiness from observed milestone acceptance.

## Implementation Decisions

- **Use the existing application and Tool Broker seams.** Direct and Code Mode edits continue through the same per-edit approval, validation, and mutation path. Add workspace behavior at that boundary rather than in a provider, an LSP client, or the CLI renderer. Preserve existing file restrictions, M2 Code Mode isolation and project-check rules, and M3 resume and handoff behavior.
- **Make workspace selection explicit and durable.** New `run` and `chat` sessions default to direct mode and accept `--workspace direct|worktree`. The worktree option requires a conventional Git checkout with a valid current commit. Create a separate task branch and checkout from committed contents only. Do not change the source index, branch, or working files, or run checkout hooks, external filters, or submodule setup. Report the checkout path and retain it after exit. Pin its identity to the session; resume from that same checkout, never recreate it or fall back to direct mode. Verify that a linked checkout is Thrasymedes-managed before allowing it; do not relax Git metadata exclusions for file tools.
- **Journal bounded per-edit recovery data privately.** Use the existing append-only session journal outside the workspace. Before publishing an approved edit, record its path, exact bounded preimage and intended postimage, hashes, modes, affected path's staged baseline where applicable, and source event reference. Require durable completion before treating it as a workspace checkpoint or attributing it in review. Retain exact snapshots for local recovery, never for model context or evidence lookup. There is no script-wide checkpoint.
- **Keep live inspection separate from attribution.** `thras git status` reports live checkout state; `thras diff --session ID` uses that session's recorded approved transitions, not `git diff HEAD` or a fresh whole-file comparison. A later user edit does not become part of a known patch. When intervening changes make the recorded transitions ambiguous, report the affected path instead of giving it a falsely combined patch. Unknown effects and project-check side effects do not count. These commands make no provider call and do not stage or modify files.
- **Restore one direct-mode checkpoint per explicit request.** `thras checkpoint list --session ID` shows identifiers, paths and recovery status without raw file snapshots. `thras undo --checkpoint ID` addresses the owning session and only accepts the newest unreverted checkpoint for its path. In that same checkout, revalidate the path, file identity, current content hash and mode against the recorded post-edit state immediately before publication. Refuse a missing, replaced, changed, ambiguous, or unknown target. Restore only the exact preimage and mode; do not patch-merge over user changes, touch Git metadata or the index, or delete unowned artifacts.
- **Distinguish interruption from success and serialize mutations.** Record restore intent before writing and completion afterward. An edit or restore interrupted without a durable outcome remains unknown even if the intended bytes are present. Identify the affected path, exclude its unresolved changes from attribution, refuse automatic restore, and require manual inspection; resume never replays actions or approvals. Serialize Thrasymedes mutations across sessions in a workspace, not just writes to a session journal. This lock does not control external processes; revalidate at the write boundary and do not claim a transaction across files.
- **Discover Node project metadata without executing it.** Recognize npm and pnpm workspace declarations and member packages, root and package TypeScript configs, available script names, and the supported npm, pnpm, Yarn and Bun lockfiles. `thras project` is a local, read-only view. Do not imply Yarn or Bun workspace traversal or add authorization to execute package-level scripts. Keep the existing pinned root npm checks and developer-configured manual checks, with their existing separate approval and stale-definition refusal. For a managed checkout, pass the owning session ID to commands that accept an optional `--session`.
- **Use one opted-in LSP client for CLI and direct broker tools.** Require `--enable-lsp` for launch during `run`, `chat`, `resume`, and standalone `thras lsp`. No repository setting, model request, or persisted opt-in substitutes for it. Resolve the installed server through trusted paths outside the checkout, use project TypeScript when available, and do not pass provider credentials or install packages. Treat launching as trusting the project toolchain, not as OS isolation. If disabled, missing, or unavailable, explain the limitation and keep ordinary coding usable.
- **Keep the LSP surface read-only and bounded.** Support definitions, references, hover, document symbols, workspace symbols, and diagnostics for TypeScript and JavaScript. Use the selected checkout, workspace-relative file paths, and zero-based UTF-16 positions. Bound request time and result size, clean up the process, and do not return out-of-workspace locations. Share the same operations between `thras lsp` and direct Tool Broker tools. No LSP mutations, arbitrary server-triggered commands, or Code Mode access.

## Testing Decisions

- **Primary seam: the real CLI process.** Use a scripted provider, the actual Tool Broker, private session journals, a real approval terminal where required, and disposable filesystem and Git fixtures. Assert CLI receipts, real file bytes and modes, reference locations, Git index state, and child lifetime. Avoid tests that depend on private module layout or assert Git command sequences. Use a focused LSP transport test only where malformed responses or timing cannot be made deterministic at the CLI; it does not replace the real-server gate.
- **Prior art:** the [scripted CLI process fixture](../../cmd/thras/run_test.go), [edit review tests](../../cmd/thras/edit_test.go), [Code Mode tests](../../cmd/thras/code_mode_test.go), [npm check tests](../../cmd/thras/npm_check_test.go), and [M3 BUG-04 crash and independent verification gate](../../cmd/thras/m3_gate_test.go). Reuse their provider, terminal, restart and independent-verifier patterns rather than adding a new runner just for M4.

| ATS criterion | Observable evidence |
|---|---|
| M4-AC-01 | Approve direct and nested edits in a dirty checkout. Verify staged and untracked content survives, live status and a local agent-only diff describe different things, and same-file user edits and project-check effects are not included. Introduce a user change between two approved edits and verify ambiguous attribution is reported rather than folded into the patch. |
| M4-AC-02 | Restore a matching checkpoint and check exact bytes, mode, and unchanged index. Refuse stale, unknown, foreign and non-newest targets. Interrupt an edit before the result record and interrupt a restore before completion; verify that even matching intended bytes are not treated as known success and no action is replayed. Exercise simultaneous mutation attempts from separate sessions. |
| M4-AC-03 | Create a managed worktree from a dirty source, verify the starting commit, separate branch and pristine source index and files. Show that ignored secrets/dependencies are absent and checkout hooks or external filters were not executed. Exit and resume from the original worktree; refuse other, removed, moved or replaced checkouts without fallback. Verify direct mode in a plain directory still works. |
| M4-AC-04 | Discover npm and pnpm metadata without launching project processes or writing files. Check disabled and unavailable LSP, cancellation and output bounds, and no provider credentials in the launched process. On pinned TS-01, exercise a real cross-package definition/reference and diagnostic, have the scripted provider use real references to request individually approved edits, and run an independent verifier outside the workspace. It verifies the rename at declarations and call sites, passing typecheck, and an unrelated same-spelled string left unchanged. |
| M4-AC-05 | Record deterministic test results, fixture revision and toolchain versions, elapsed time, tool outcomes, changed paths and verifier result, plus a failure review. A skipped or mocked TS-01 run is not passing evidence; no new live model trial is required. |

## Out of Scope

- Automatic workspace mode selection, mode switching, task-branch cleanup or integration, copying local environment files, dependency provisioning from Thrasymedes, or treating a worktree as an OS sandbox.
- Interactive review and commit, push, or PR proposal/approval workflows (M6); arbitrary shell and expanded project-check execution; parallel writers.
- Batch or merge-based undo, automatic reconciliation of unknown effects, or rollback of unowned or project-check changes.
- New language servers, persistent semantic indexes, project-installed launchers chosen by the repository, LSP-driven writes, and LSP inside Code Mode.

## Further Notes

- [TS-01](../../evals/case-catalog.yaml) is currently a case design, not executable evidence. Publish the pinned pnpm fixture and independent verifier under `evals/`. Record exact toolchain versions and provision them explicitly outside Thrasymedes. No implicit downloads or new live-model trial are part of acceptance.
- The current source already has per-edit review, atomic file replacement, a private session journal, and same-workspace resume. The existing journal lock is per session, not per workspace; root npm discovery and the current linked-checkout refusal do not yet satisfy M4.
- `ready-for-agent` means the spec is ready. It is not permission to code, proof of implementation, or milestone signoff. Wait for the developer to invoke `implement`.
