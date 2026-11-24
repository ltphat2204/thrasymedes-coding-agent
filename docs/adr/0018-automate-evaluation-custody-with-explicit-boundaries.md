# Automate evaluation custody with explicit boundaries

Status: Accepted execution model; implementation deferred.

The user wants the agent to operate ticket 15, including private preparation and qualification, rather than assigning those tasks to the maintainer. Use a coordinator, a private evaluation custodian, an isolated qualification runner and an independent evidence reviewer; fresh-context subagents may carry the custody and review roles. The coordinator receives only reviewed aggregate findings and opaque evidence references. Private candidate contents and failure diagnostics must not feed product tuning. This keeps the workflow agent-operated while preserving the prospective holdout decision in [ADR 0017](0017-preserve-m8-signoff-comparability.md).

Role separation is an information-handling discipline, not OS isolation. Retain the actual account or VM boundary required by [ADR 0015](0015-isolate-internal-benchmark-grading.md), and do not count automated approval as the human Terminal evidence required by the current runbook. Unavailable permissions and missing required human evidence remain explicit blockers; this decision does not waive the protocol to promise unattended completion.

The [ticket 15 closure spec](../../.scratch/m8-internal-benchmark/ticket-15-closure-spec.md) defines responsibilities, evidence and stop conditions. This is a documentation-only decision for the existing [M8 milestone](../milestones/0009-internal-benchmark.md); product binaries, acceptance thresholds and live-authorization requirements are unchanged.
