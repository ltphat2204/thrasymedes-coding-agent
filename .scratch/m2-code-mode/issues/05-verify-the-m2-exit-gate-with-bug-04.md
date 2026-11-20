# 05: Verify the M2 exit gate with BUG-04

**What to build:** Produce a reproducible, offline BUG-04 demonstration and the evidence needed to close the M2 gate. Grade the workspace with an independent verifier, not the script's account of its own result.

**Blocked by:** [03 — Apply approved edits and safely reuse saved scripts](03-apply-approved-edits-and-reuse-saved-scripts.md) and [04 — Summarize completed project-check logs in Code Mode](04-summarize-completed-project-check-logs.md).

**Status:** resolved on `67858aa`. [Evidence](../../../evals/bug-04/m2-evidence.md).

- [x] A scripted provider drives the actual CLI from a fresh pinned BUG-04 baseline through one saved script with at least five nested calls. Individually approve the fix and separately approve the direct project check. The project check and independent verifier outside the agent workspace pass.
- [x] Match the one bounded provider result to the inspectable trace and account for every nested call and its policy outcome. Verify on the integrated revision that resume does not replay effects.
- [x] Collect the deterministic results and real macOS worker-isolation evidence for the integrated revision. Verify the limits, failure and cancellation outcomes, discovered checks, and same-session log access covered by the preceding tickets. Mock isolation alone does not pass the gate.
- [x] Record the harness revision, fixture and platform metadata, model-facing bytes versus retained trace bytes, call outcomes, and a failure review. If any criterion lacks evidence, record the blocker and leave the gate open. No live model trial is required.

[Parent spec](../spec.md) · [M2 acceptance criteria](../../../docs/milestones/0003-code-mode.md#acceptance-criteria) · [BUG-04 fixture](../../../evals/bug-04/README.md) · **Covers:** M2-AC-01/04 and evidence for the full M2 gate.
