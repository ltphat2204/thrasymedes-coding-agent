# M2 — Code Mode + macOS safety vertical slice

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m2--code-mode--macos-safety-vertical-slice)

## Scope

- Saved JS scripts, separate Go worker, brokered nested calls, bounded aggregate results, inspectable trace, OS isolation capability detection, explicit limited-trust fallback policy.

## Acceptance criteria

- 5+ nested calls execute in one code script, output is summarized, traces show all calls and policy outcomes; privileged operations cannot be smuggled through shell.

See the [shared M0–M7 requirements](README.md).
