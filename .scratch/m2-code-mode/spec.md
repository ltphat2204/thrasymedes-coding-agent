# M2 — Code Mode + macOS safety vertical slice

Status: passed on `67858aa`; see [M2 acceptance evidence](../../evals/bug-04/m2-evidence.md).

Version: 0.1 · [Milestone](../../docs/milestones/0003-code-mode.md) · [Acceptance criteria](../../docs/spec/0001-go-coding-harness/ats.md#m2--code-mode--macos-safety-vertical-slice) · [ADR-0009](../../docs/adr/0009-require-verified-isolation-for-code-mode.md)

## Problem Statement

As a developer, I want Thrasymedes to inspect several files and propose a fix without sending every intermediate result back to the model. I still need to approve changes individually, see what actually happened, and know which effects remain if a script fails. I also want common npm checks available without configuring each command by hand, but I don't want repository scripts to run without review or old commands to run silently after a project changes.

## Solution

Offer Code Mode automatically when macOS worker isolation is verified. Run saved JavaScript in a separate Go worker with synchronous access only to brokered reads, approved edits of existing files, and bounded logs of completed project checks from the same session. Give the model one bounded summary and the developer a trace they can inspect locally. If the worker boundary cannot be verified, explain why and continue with direct tools.

Discover the root npm `test`, `build`, and `lint` checks that exist, and save their exact commands and definitions with the Session. Discovery executes nothing. A Project check is always a separately approved direct action in a Trusted disposable workspace. The developer can review its output or let a script summarize the completed log without running the check again.

## User Stories

1. As a developer, I want the agent to batch several tool actions in one Code Mode script, so that intermediate results don't require separate model round trips.
2. As a developer, I want Code Mode offered automatically when isolation passes, so that I don't have to select a mode before each task.
3. As a developer, I want a clear explanation when isolation cannot be verified, so that I know why the CLI is using only direct tools.
4. As a developer, I want direct tools to remain available when Code Mode is unavailable, so that I can keep working under the existing trust rules.
5. As a developer, I want generated JavaScript isolated from credentials, ambient files, the network, and process execution, so that a script gets no authority beyond the Tool Broker.
6. As a developer, I want every Nested tool call checked against workspace policy, so that running a script does not authorize all its actions.
7. As a developer, I want scripts to read existing workspace files through the same rules as direct reads, so that the script cannot broaden the set of files it can access.
8. As a developer, I want to review each proposed edit individually, so that approval for one change doesn't approve the next.
9. As a developer, I want denied or unattended edits to leave the target unchanged, so that a script can't make a change without my approval.
10. As a developer, I want shell, check execution, and privileged Git requests refused inside Code Mode, so that they cannot gain authority by being wrapped in JavaScript.
11. As a developer, I want to inspect the exact saved script, so that I can see the program the agent asked to run.
12. As a developer, I want explicit script reuse limited to its owning Session with fresh approvals, so that saved source cannot carry permissions into a new run.
13. As a developer, I want the model to get one bounded summary and trace reference, so that large intermediate outputs don't crowd out the rest of the task.
14. As a developer, I want to see when summary output is truncated, so that I don't mistake partial output for the whole result.
15. As a developer, I want one CLI command to open a trace by ID, so that I can inspect every recorded call and policy outcome without consulting a provider.
16. As a developer, I want a fixed limit on nested calls and elapsed time, so that a runaway script cannot keep the turn waiting indefinitely.
17. As a developer, I want an edit still awaiting approval at the deadline not to take effect, so that a late answer can't authorize expired work.
18. As a developer, I want completed edits reported when a script fails, so that I know what remains in the workspace.
19. As a developer, I want an Unknown tool outcome clearly marked, so that a missing result is not mistaken for a success, a failure, or a rollback.
20. As a developer, I want resume to preserve history without replaying scripts, edits, or checks, so that reopening a Session doesn't repeat side effects.
21. As a developer, I want existing root npm `test`, `build`, and `lint` checks discovered at Session creation, so that I don't need to configure each one by hand.
22. As a developer, I want discovery to neither execute commands nor write into my repository, so that starting a Session does not modify or run my project.
23. As a developer, I want the agent to request a discovered check by name, so that it cannot supply its own command or arguments.
24. As a developer, I want to see both the exact command and the script definition before every direct check run, so that I can approve what will execute.
25. As a developer, I want resume to preserve the original check definitions and refuse a changed one with clear guidance, so that it cannot silently run a different script.
26. As a developer, I want a new Session to rediscover current project checks, so that I can use an intentionally changed definition.
27. As a developer, I want my existing manual Project check to keep working, so that unsupported projects and explicitly configured workflows still work.
28. As a developer, I want the observed check status, run ID, and bounded output, so that I can distinguish the process result from the agent's account of it.
29. As a developer, I want a script to read the completed log for a run in the same Session, including after resume, so that it can summarize failures without repeating the check.
30. As a developer, I want missing, incomplete, and other-session logs refused, so that a script cannot read data from another Session or report an unfinished check as complete.
31. As a maintainer, I want an offline end-to-end task graded by an independent verifier, so that success does not depend on paid inference or the script's own summary.
32. As a maintainer, I want real macOS isolation evidence, metrics, and a failure review, so that I can tell which limits and controls were actually demonstrated.

## Implementation Decisions

- **Ownership and availability.** Keep the existing Go agent loop, provider adapters, and Tool Broker. The application offers `code` on `run`, `chat`, and `resume` only after checking a macOS OS-isolation capability. No opt-in flag, unsandboxed override, or broader privileges on failure. An unavailable capability is explained and doesn't disable the existing direct tools.
- **Worker boundary.** Treat model-authored JavaScript as untrusted. The separate Go worker receives no credentials or ambient filesystem, network, or process APIs. Its only tool authority is a narrow, authenticated, size-bounded IPC channel to the Tool Broker. Goja and Seatbelt are candidates, not approved substitutes for evidence that the boundary works. Calls are synchronous in M2.
- **Tool policy.** The same Tool Broker validates direct and nested workspace actions independently, using existing path, edit-precondition, and approval checks. M2 scripts can read and request edits to existing files and read eligible completed check logs. They cannot create files, use shell, execute a Project check, or perform privileged Git actions. Script approval never supplies edit approval.
- **Run lifecycle and limits.** Persist new script source atomically before execution. Saved references are same-Session only, and explicit reuse creates a fresh run. Cap each script run at 25 Nested tool calls, 8 KiB of model-facing result, and 60 seconds including approval waits. Stop further actions on exhaustion or cancellation; do not apply an edit whose approval wait outlasts the deadline. Distinguish completed edits from Unknown tool outcomes and do not roll back or replay them automatically.
- **Provider and trace contracts.** Send one bounded result for the `code` invocation, with a summary, outcome, truncation indication when required, and a trace reference. Do not send each nested result as a separate provider message. Keep the exact script and per-call outcomes, including approval and denial, in private Session artifacts. Expose a single local CLI trace command by ID. Preserve the existing protections for credentials and report only results supported by the recorded evidence.
- **Check discovery and pinning.** On a new Session, discover existing `test`, `build`, and `lint` definitions only from the workspace root npm package manifest. Persist their names, exact commands, and definitions in Session state, not the repository. Preserve the legacy `THRAS_PROJECT_CHECK` path. On resume, keep the saved set rather than rediscovering. Refuse stale definitions and direct the developer to a new Session.
- **Check execution and log access.** Allow the agent to choose a discovered check by name, not supply command text or arguments. Each run is direct and requires fresh approval after showing the command and script definition, under the existing Trusted disposable workspace rules. Return the recorded status, exit code when available, run ID, and bounded output. A Nested tool call can use that ID to read a completed log in the owning Session; log access never starts a process. A verified worker is not a sandbox for direct project checks.

## Testing Decisions

- **Primary seam: the public CLI with a scripted provider.** Verify behavior from offered tools, provider tool-result messages, approval prompts, exit status, filesystem and process effects, persisted Session records, and the trace inspection command. Exercise the CLI/application, Tool Broker, Session store, and worker together rather than asserting private methods or an exact IPC transcript. Reuse the existing subprocess, scripted-provider, and terminal-approval harnesses from the BUG-04, edit, Project check, and resume tests. Add no production bypass for testing.
- **M2-AC-01 — Pinned coding fixture.** Drive one saved script with at least five Nested tool calls through the actual CLI. Review the edit, separately approve the Project check, and run the independent BUG-04 verifier outside the agent workspace. Verify that the model receives one bounded script result and the local trace accounts for every nested call and policy outcome.
- **M2-AC-02 — Real macOS isolation.** Supplement the CLI evidence with a real worker-boundary check using harmless fixtures. Verify that the broker IPC works and ordinary host filesystem, network, and process access is denied. Exercise unverified capability fallback without executing guest source. Verify that forbidden nested shell, check, and privileged Git requests are denied and leave no process or Git effects. A mock can test refusal behavior but cannot satisfy the OS isolation gate.
- **M2-AC-03 — Limits, failure, and resume.** Verify the call, byte, and time caps; cancellation and worker failure; a deadline while awaiting edit approval; and a failure after an approved edit. Inspect traces for completed, denied, and unknown outcomes. Confirm partial edits are left in place, resume does not replay, foreign script references fail, and explicit same-Session reuse requires new approval.
- **M2-AC-04 — Evidence.** Capture deterministic test results and fixture and macOS run metadata. Compare model-visible bytes with retained trace bytes, record call outcomes, and document the failure review. Do not claim a passing milestone without both the independent verifier and real macOS evidence. No fresh live model trial is required.
- **M2-AC-05 — Discovered checks and logs.** Use a disposable root npm fixture to demonstrate discovery without execution or repository writes, exact approval previews, declined runs with no effects, unchanged and stale definitions on resume, rediscovery in a new Session, and legacy manual checks. Use check-run IDs to verify bounded log access before and after resume, refusal of incomplete or foreign runs, and zero extra process launches from log reads.

## Out of Scope

- Arbitrary shell, nested check execution, privileged Git workflows, file creation, search tools, and new MCP or network tools in Code Mode.
- Node.js execution inside the worker, parallel nested calls, and asynchronous JavaScript tool orchestration.
- Non-npm package-manager discovery, monorepo or subpackage discovery, and conflict-aware restoration (M4).
- Model-driven lookup of general historical traces (M3), automatic rollback or recovery replay, and unsandboxed Code Mode.
- New provider routes, a TUI, or a live model acceptance trial for M2.

## Further Notes

- The [glossary](../../GLOSSARY.md), [PR-03](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements), [SR-03](../../docs/spec/0001-go-coding-harness/srs.md#sr-03), and [FSD §10](../../docs/spec/0001-go-coding-harness/fsd.md#10-code-mode-required-detailed-design) are the maintained sources for terminology and behavior. Follow the [Tool Broker decision](../../docs/adr/0002-broker-all-tool-execution.md) and the [existing direct-check trust decision](../../docs/adr/0007-limit-m0-execution-to-configured-project-checks.md).
- The [BUG-04 fixture](../../evals/bug-04/README.md) and prior [M0 evidence](../../evals/bug-04/m0-evidence.md) provide test assets and prior art; they do not establish M2 acceptance. The exact supported macOS backend remains to be verified.
- This is the working specification; the linked evidence records the tested implementation and platform limitations.
