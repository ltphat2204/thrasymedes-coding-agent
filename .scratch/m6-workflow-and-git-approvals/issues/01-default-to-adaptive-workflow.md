# 01: Default to adaptive workflow

**What to build:** Select and explain a workflow automatically for ordinary CLI requests. Keep small work direct while making the selected phases, execution posture, and preference inputs inspectable after the task.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] A trivial request with no workflow flag goes straight to implementation without a mandatory interview, spec, ticket, or extra provider request for routing. An unclassified request with no reason to block starts as one work unit.
- [ ] Routing uses deterministic task signals and only active structured choices from the resolved M5 preference snapshot. Prose-only, conflicting, and inapplicable preferences cannot select phases.
- [ ] The CLI explains the recorded phases, separate `focused`, `standard`, or `controlled` posture, reasons, preference inputs, and overrides after restart and compaction, without consulting a provider to explain them.
- [ ] The direct override skips optional phases only. It does not lower the selected safety posture or relax existing broker policy.

**Source:** [M6 spec](../spec.md) · M6-AC-01
