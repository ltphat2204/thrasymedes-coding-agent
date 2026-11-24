# Use M8 to diagnose core weaknesses

**Status:** Accepted; changes the M8 acceptance scope, not an acceptance result.

M8 uses a bounded diagnostic benchmark on public fixtures to prioritize fixes and verify their effects. The first round is `TS-01`, `BUG-01` and `BUG-06`, with at most two new live attempts per case and six total. Preserve old attempts and metrics without treating them as results under the new gate. A diagnostic report can close with unresolved weaknesses. [ADR 0022](0022-verify-tui-before-the-developer-pilot.md) assigns the existing three-case and safety evidence to M8 exit, before M9 and the later developer pilot.

Defer the private holdout, 48 qualification receipts, 80-attempt matched schedule and delegation study to a separately scoped comparative evaluation. Ticket 20 and its restricted GPT route are not prerequisites for M8 and are not to be used as part of this round. This does not waive grader isolation, operator approvals, the no-replay boundary, data custody, or separate live authorization. Reuse existing tooling and evidence where the test conditions still match.

See the [M8 milestone](../milestones/0009-internal-benchmark.md), [product scope](../spec/0001-go-coding-harness/prd.md#delivery-and-success-criteria), and [acceptance protocol](../spec/0001-go-coding-harness/ats.md#215-experimental-protocol-repeatability-baseline-and-ablation).
