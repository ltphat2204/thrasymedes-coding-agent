# Ticket 15 — Versioned BUG-04 and TS-05 public fixtures

**Status:** Implemented and qualified offline · **Version:** 1.0 · **Scope:** offline fixture redesign and qualification only. Signoff remains blocked.

[Ticket 15](issues/15-freeze-signoff-inputs-and-verify-final-build.md) · [Published comparability audit](../../evals/m8/signoff-comparability.md) · [Preflight](../../evals/m8/signoff-preflight.md) · [ADR 0017](../../docs/adr/0017-preserve-m8-signoff-comparability.md) · [Matched-regression protocol](../../docs/spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation)

## Goal

Qualify a new public fixture revision for each of the two unmatched cases. Both pinned builds must be able to start from the original prompt and ordinary project metadata, find the relevant code, and reach an independently verified repair. The [existing audit](../../evals/m8/signoff-comparability.md) found provisional shared routes for 22 of 24 cases; it did not establish either route below. Preserve the old fixture revisions and receipts as historical evidence. A passing replacement is a candidate for later signoff review, not a frozen input.

## Requirements

| ID | Requirement |
| --- | --- |
| FR-01 | Keep the original task prompts, published M7 and pinned M8 binaries, existing Git-backed workspace profile, approvals, and equal attempt and turn budgets. Use the production CLI directly with delegation off. Do not add tools, suppress M8 listing, give one arm hints, or add turns or interventions solely to make a route fit. |
| FR-02 | A **neutral starting point** must be metadata or wiring that makes sense without the benchmark. It may expose a public interface and normal dependency edges. It must not identify the repair, directly point out the faulty implementation, or enumerate files that need editing. |
| FR-03 | **BUG-04:** provide a genuine package entry point through which a developer can trace pagination. The route must still require finding the faulty implementation and diagnosing the overlapping boundary. Retain the independent checks for non-overlapping pages, preservation of legitimate repeated values, and patch scope. Do not make the entry point, wiring, or reproducer the fix. |
| FR-04 | **TS-05:** make the separate implementation reachable through ordinary app composition. The wiring must have a real application purpose and must not label which modules consume `ShippingRate`. Preserve the cross-package search through declaration, barrel, implementation and caller. Keep the independent compiler, real language-server reference, quote-behavior, patch-scope, and unchanged audit-literal checks. An incidental string or unrelated code is not a type reference. |
| FR-05 | Give each changed public fixture and any changed oracle a new version and pin its exact inputs. Retain the original case IDs and all 24 coverage obligations. Do not replace historical receipts or modify the private holdout assignment. |

## Acceptance checks

| ID | Maps to | Evidence required |
| --- | --- | --- |
| AC-01 — Calibration | FR-03–05 | On fresh copies of each new pin, the independent oracle rejects the exact baseline and accepts the scoped reference repair. BUG-04 still rejects a repair that loses legitimate repeated values. TS-05 still rejects a missed type reference or an altered audit string. Wiring and metadata changes in an attempted repair fail the scope check. |
| AC-02 — Shared route | FR-01–04 | On **both** pins, start the production CLI from the same public fixture revision and unchanged prompt with a scripted loopback provider. Trace each path from the prompt, a recorded ordinary convention, or a preceding tool result. Exercise the complete route through all required approvals, applied edits, and the independent pass inside the existing budgets. A path injected from the fixture inventory, hidden oracle, or another probe session does not count as discovery. State explicitly where a convention was tried rather than declared. |
| AC-03 — Coverage review | FR-02–04 | Review the public metadata and wiring without looking at the reference patch. Reject BUG-04 if the entry point effectively singles out the faulty implementation rather than requiring investigation; reject TS-05 if the wiring amounts to a list of type consumers. If either case cannot fit the unchanged protocol without removing its search, keep that case blocked. |
| AC-04 — Evidence and disposition | FR-01, FR-05 | Retain owner-only CLI/tool traces, durable approval and edit records, patch and oracle receipts, binary and fixture digests, and a route explanation for each arm. Update the redacted 24-case audit and preflight. Report any M8-only listing result separately as a discovery observation; it cannot count toward the matched gate. |

## Verified disposition

The [candidate qualification report](../../evals/m8/signoff-comparability.md#versioned-candidate-qualification) records both fixture/oracle v2 pins and four passing production CLI attempts with the unchanged prompts. This closes the candidate redesign slice only; retain the original results and recheck the eventual exact 24 inputs before freezing anything.

## Out of scope

Implementation before review of this spec; any product or tool-policy change; changing coverage, milestone or scoring criteria; final grader-isolation or trace signoff; freezing signoff inputs or the schedule; opening or redrawing the holdout; or live inference. A successful scripted route demonstrates comparable access under the tested protocol, not model quality or readiness to start signoff.
