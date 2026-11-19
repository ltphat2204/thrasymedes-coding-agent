# M0 — CLI and agent loop

Status: implemented; live acceptance open

Version: 0.1 · [Deterministic evidence](../../evals/bug-04/m0-evidence.md) passed; [ticket 06](issues/06-verify-live-bug-04.md) remains open

## Problem Statement

As a developer working on a JavaScript project on macOS, I can launch `thras`, but it cannot yet inspect the workspace, fix a bug, or run a project check. I need to see what the agent is doing, approve changes and code execution, cancel when necessary, and come back to the same session without accidentally repeating an action.

## Solution

Ship a Go-native CLI with one-shot `thras run`, line-oriented `thras chat`, and `thras resume`. Use one configured OpenAI Responses account and stream model and tool progress. In a trusted disposable workspace, the agent can read files, propose an edit, and request the project check that I configured. It can apply the edit or run the check only after I approve that exact action. The session records enough evidence to continue later, without treating an interrupted action as completed or safe to repeat.

## User Stories

1. As a developer, I want to run one coding task from the command line, so that I can request a small bug fix without starting a chat.
2. As a developer, I want to send follow-up prompts in a line-oriented chat, so that the agent can use the context from previous turns.
3. As a developer, I want to use one configured model account directly, so that I do not need another coding agent to run `thras`.
4. As a developer, I want clear errors for missing credentials, invalid models, and incompatible model capabilities, so that I can correct my setup instead of seeing a stalled task.
5. As a developer, I want to see model text and tool progress as they happen, so that I can follow or interrupt the work.
6. As a CLI integrator, I want text, JSON, and streamed JSONL output, so that I can choose a human-readable view or consume structured events without parsing terminal prompts.
7. As a developer, I want the agent to read source and tests within the workspace, so that it can investigate the bug before proposing a change.
8. As a developer, I want to see the target and change before approving an edit, so that I know exactly what will be written.
9. As a developer, I want edits to fail if the reviewed file changes before application, so that approval cannot authorize overwriting a newer change.
10. As a developer, I want to configure the project check myself and review it before it runs, so that the model cannot choose an arbitrary executable or arguments.
11. As a developer, I want to see the project check's exit status and bounded output, so that I can distinguish a test failure from a passing fix or execution error.
12. As a developer, I want to reject an edit or check without it taking effect, so that I can steer the task safely.
13. As a CLI integrator, I want unattended runs to refuse approval-gated actions and return a documented status, so that they cannot hang or silently consent.
14. As a developer, I want a clear warning that the project check runs with my user privileges, so that I only use M0 on workspaces whose code I trust.
15. As a developer, I want to cancel an active turn, so that an in-flight model request or project check stops and no later tool call starts for that turn.
16. As a developer, I want a local record of messages, tool calls, and approval outcomes, so that I can see what happened without exposing provider credentials.
17. As a developer, I want to reopen a session and ask a follow-up against the same workspace, so that I don't need to repeat the original conversation.
18. As a developer, I want an unfinished edit or check reported as having an unknown outcome, so that I can inspect the workspace before authorizing any fresh work.
19. As a maintainer, I want repeatable CLI tests without live credentials, so that I can check tool authorization, cancellation, and resume behavior in CI.
20. As a maintainer, I want a live model to fix the BUG-04 pagination issue and run the project check, so that I can verify the full integration rather than infer it from mocks.
21. As a maintainer, I want an independent verifier and a failure review with run metrics, so that I can judge the result without relying on the model's summary.

## Implementation Decisions

- Use one Go agent loop for all three CLI commands. A model-provider adapter handles OpenAI Responses streaming, function-call continuation, and reported usage. Use a supported pinned Go SDK; source `OPENAI_API_KEY` from the environment. Do not invoke another coding-agent process. Node is only needed to run the project check, not to start `thras`.
- Use one configured model route. Reject an unusable route with an actionable error; do not silently fall back to another provider. Use the selected session's workspace and route when resuming, rather than silently switching them.
- Stream progress as plain text or typed JSONL events; JSON emits a structured result. Keep prompts and warnings out of machine-readable output. Record final status and the session identifier so that callers can find the result and resume it.
- Run reads, edits, and project-check requests through the Tool Broker. Validate inputs, confine file operations to the selected workspace, reject paths that escape it (including via symlinks), and exclude Git metadata. Limit tool output before returning it to the model. Use bounded tool execution and a bounded turn so an unproductive tool loop can stop.
- Allow only a human-configured project check, invoked as an executable with fixed arguments rather than through shell evaluation. The model cannot supply or change the command, arguments, working directory, or environment. Do not pass model API credentials to the child process. Project code still runs as the invoking user: M0 is not an OS sandbox and must not be used for untrusted repositories.
- Require explicit approval per edit or project check. Present the exact change or command and its scope before execution; revalidate the reviewed edit against current contents. Denial, non-interactive mode, or unavailable approval input cannot execute the action. Persist the decision or blocked request; a non-interactive exit does not grant an approval that can be replayed later.
- Store a local, private append-only JSONL session with versioned, ordered events. Record tool starts before execution and record results after execution. Keep credentials out of prompts, subprocess environments, and logs; treat session data containing source and tool output as private.
- Make cancellation stop the active model request or project check and prevent later calls in the same turn. Do not claim cancellation undid effects. On resume, restore history and never dispatch old edits or checks from the log. When a recorded tool start lacks a result, show the unknown outcome and require the user to inspect and provide a fresh instruction before continuing. A new action still requires a new approval.

## Testing Decisions

- Use the public CLI as the primary test seam. Exercise the same loop, broker, and session store in tests as in live use. Use a scripted OpenAI Responses endpoint through test-only wiring, temporary workspaces, and a real local project check. Do not add an endpoint override to the shipped CLI for this test. Assert on observable events, exit status, file changes, process effects, and reopened session history rather than private structs or call order unrelated to safety.
- Cover successful read–edit–check continuation; `run`, `chat`, and `resume`; streamed text and JSONL plus valid JSON results; missing or incompatible provider configuration; malformed tool calls; path escapes; stale edits; denied and non-interactive approvals; cancellation during provider and check execution; and an interrupted tool call with no automatic replay. Verify denied edits leave the file intact and denied checks never start a process.
- Turn planned case BUG-04 into a pinned, disposable JavaScript fixture with no package-install step. Observe the failing `node --test` baseline, let the live model fix it and run the approved project check, then verify pagination boundaries and patch scope with a separate oracle outside the agent workspace. Reopen the session and demonstrate a follow-up without repeating the earlier edit or check. The acceptance path must not depend on a Pi or Node coding-agent process.
- Capture ATS attempt metadata and at least the elapsed time, verifier result, model and tool call counts, approval outcomes, changed files, and provider-reported usage and cost when known. Record unknown values explicitly. Document observed failures and the review outcome; if the live step is not run, say why and leave live acceptance open. Keep raw traces private.
- Prior art: the ATS specifies deterministic contract and fault tests plus live trials, and the case catalog describes BUG-04. The repository does not yet have an executable M0 fixture or test suite.

## Out of Scope

- Arbitrary model-selected shell commands, execution against untrusted repositories, OS isolation, and Git commit, push, or pull request actions.
- Multi-account or multi-provider management, custom endpoints, discovery, quota routing, and automatic fallback.
- Code Mode, checkpoint journals, managed worktrees, compaction, automatic recovery of interrupted actions, and durable approval grants.
- LSP, skills, MCP, hooks, memory, delegation, and TUI; a general benchmark runner or pilot rollout.

## Further Notes

- Product and system traceability: [PR-01 and PR-04](../../docs/spec/0001-go-coding-harness/prd.md#product-requirements), [SR-01 and SR-10](../../docs/spec/0001-go-coding-harness/srs.md), and the [FSD](../../docs/spec/0001-go-coding-harness/fsd.md) for providers, CLI, loop, and sessions.
- Delivery and evidence: [M0 milestone](../../docs/milestones/0001-cli-and-agent-loop.md), [M0 acceptance](../../docs/spec/0001-go-coding-harness/ats.md#m0--minimal-end-to-end-go-coding-agent-and-cli), [ATS evaluation protocol](../../docs/spec/0001-go-coding-harness/ats.md#21-evaluation-system--exactly-two-levels-normative-v09), and [BUG-04](../../evals/case-catalog.yaml).
- Architecture: [Go ownership](../../docs/adr/0001-own-the-go-harness.md), [brokered tools](../../docs/adr/0002-broker-all-tool-execution.md), [Git approvals](../../docs/adr/0005-gate-git-actions-on-reviewed-proposals.md), and [M0 project-check boundary](../../docs/adr/0007-limit-m0-execution-to-configured-project-checks.md). Use the [project glossary](../../GLOSSARY.md) for terminology.
