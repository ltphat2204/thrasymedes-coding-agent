# M7 — Lightweight coding delegation B

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b)

## Scope

- Same agent loop for fresh-context children, bounded child sessions/tools/budgets, concurrent read-only code-inspection/review, one writer per workspace, parent/child trace lineage, cancellation and provider cost attribution.

## Acceptance criteria

- read-only child parallelism and exclusive writer lease are demonstrated on real TS repos; no child broadens parent privileges; independent code review references pinned evidence.

See the [shared M0–M7 requirements](README.md).
