# 03: Pause and resume at alignment

**What to build:** Let a developer leave an alignment decision pending and resolve it from a later invocation without relying on a running process or a model message.

**Blocked by:** [01: Default to adaptive workflow](01-default-to-adaptive-workflow.md).

**Status:** ready-for-agent

- [ ] A task that needs alignment stops before implementation. Without a TTY it reports `WAITING_APPROVAL`, an ID, the shown action fingerprint, and exit code `3`.
- [ ] Inspection and plain resume show the same pending decision after restart, without advancing it or asking the provider to decide.
- [ ] An explicit decision matching the gate and fingerprint advances it at most once after revalidation. Rejection does not proceed; expired, stale, mismatched, and cross-action decisions are refused.
- [ ] Ordinary edit and project-check prompts retain their existing per-call behavior and do not become durable gates.

**Source:** [M6 spec](../spec.md) · M6-AC-03
