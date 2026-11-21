# 07: Prove the M7 exit gate on pinned TypeScript repos

**What to build:** Produce independently verifiable evidence that foreground delegation works within its documented safety and accounting boundaries on real TypeScript repositories. See the [M7 spec](../spec.md) and [ATS M7](../../../docs/spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b).

**Blocked by:** [04: Review a completed writer child's pinned changes](04-review-completed-writer-childs-pinned-changes.md), [05: Enforce child permissions inside Code Mode](05-enforce-child-permissions-in-code-mode.md), [06: Inspect interrupted children without replay](06-inspect-interrupted-children-without-replay.md).

**Status:** ready-for-agent

- [ ] Run the production CLI with scripted model responses on real disposable TypeScript repositories pinned to exact commits. Record repository provenance, revisions, starting state, and the exact reproduction steps. Keep fixtures and evaluation data in the evaluation area.
- [ ] Independently verify the repository state, expected edits, unchanged unrelated paths and Git state, and project test outcomes. Do not use the agent's summary or reviewer findings as the verifier.
- [ ] Record deterministic results and map the observations to M7-AC-01–06. Capture elapsed time and evidence of actual read overlap, lease and tool outcomes, changed paths, review fingerprint, and per-session usage and cost status. Record failures, limitations, and any unmet criteria.
- [ ] Treat the exit gate as pending until the independent verifier and deterministic checks pass and the evidence is recorded. A live provider run or a comparison against sequential execution is not part of this gate (M7-AC-06).
