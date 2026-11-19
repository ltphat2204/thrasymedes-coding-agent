# M3 — Context, compaction and persistence

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m3--context-compaction-and-persistence)

## Scope

- Model-specific budget, attempts capped at 2/boundary, anti-loop guard, historical trace pointers, safe resume, durable handoff and error receipts.

## Acceptance criteria

- long coding task survives compaction and crash without replaying side effects; context exhaustion returns actionable error.

See the [shared M0–M7 requirements](README.md).
