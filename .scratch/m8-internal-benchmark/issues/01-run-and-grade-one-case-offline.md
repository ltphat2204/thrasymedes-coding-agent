# 01: Run and grade one case offline

**What to build:** Run a complete BUG-04 task attempt through the production CLI with a scripted provider. Independently grade it and retain an attempt record and redacted summary. See the [M8 spec](../spec.md).

**Blocked by:** None (can start immediately).

**Status:** complete

- [x] The runner validates the case manifest, prepares the pinned disposable fixture, and confirms the oracle rejects the starting state and accepts a reference fix.
- [x] A scripted provider drives the real CLI with its existing approval prompts. An approved edit is verified independently; a denied edit leaves the fixture unchanged. No live provider or benchmark-only approval path is used.
- [x] The attempt record includes build and fixture provenance, outcome, usage status, and private evidence references. A missing grader or incomplete attempt cannot appear as a passing result (M8-AC-01, M8-AC-05).

Verified on macOS with the built CLI and a local scripted endpoint. The approved attempt passed the independent oracle, the denied attempt kept a clean Git checkout, a missing grader failed setup, and an incomplete CLI attempt retained an incomplete record. See the [offline runbook](../../../evals/m8/README.md).
