# 06: Fix Code Mode worker verification during live inference

**Status:** resolved on `390a08a`. See the [passing live BUG-04 evidence](../../../evals/bug-04/m2-live-codemode-launch-pass.md) and [diagnosis and earlier retests](../../../evals/bug-04/m2-live-codemode-launch-retest.md).

**Blocked by:** None.

## Problem

On `eb48d24` (macOS 26.6.2 arm64), the initial macOS isolation probe passed and the CLI offered Code Mode to `gpt-6-luna`. During the live BUG-04 turn, three worker launches failed with `unexpected inherited Code Mode worker descriptor`. No guest source ran. The CLI kept offering Code Mode; the model eventually hit the turn limit without reaching edit or project-check approval. The fixture remained unchanged and the independent verifier still found the original bug.

The exact descriptor and how it was inherited are unknown. The failure was observed after live provider I/O; that sequence does not establish the cause. See the [live evidence](../../../evals/bug-04/m2-live-chatgpt-evidence.md).

## What to build

Identify the descriptor and why it reaches the worker. Fix the launch while preserving [ADR-0009](../../../docs/adr/0009-require-verified-isolation-for-code-mode.md): an unverified worker must never receive or execute guest source. Diagnostic output must not expose descriptor paths or contents, credentials, or account identifiers.

If verification fails after Code Mode was offered, explain the failure and withdraw Code Mode for the rest of the CLI invocation, including subsequent turns in `chat` or `resume`. Refuse an unadvertised `code` request without launching another worker. Keep direct tools available under their existing policy and approval rules. A new invocation can verify again. An ordinary script failure after successful verification does not withdraw Code Mode.

## Acceptance criteria

- [x] Record the identified cause and add a deterministic macOS regression that exercises provider I/O followed by worker launch and brokered execution. The test reproduces the pre-fix failure and passes after the fix. Keep the existing negative test that rejects an unexpected inherited descriptor.
- [x] A deterministic CLI test forces verification to fail after the initial offer. No guest source runs; the failed attempt is inspectable in the trace; later model requests in the same invocation omit `code`; an unsolicited `code` request is refused without retrying the worker. Direct tools remain usable, and a fresh invocation may offer Code Mode after a successful probe.
- [x] On the fixed revision, run a fresh pinned BUG-04 fixture against the authorized ChatGPT plan route with purchased credits off and no billing or provider fallback. The live model completes a Code Mode script with brokered calls, an individually approved edit, and a separately approved direct project check that exits 0. The independent verifier passes outside the workspace, with no manual patch repair. Record the revision, selected model, trace outcomes, and verdict in a new redacted evidence file.

This follow-up does not reopen the [passing deterministic M2 gate](../../../evals/bug-04/m2-evidence.md) or change its original acceptance criteria.
