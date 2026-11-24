# 15: Freeze signoff inputs and verify the final build

**What to build:** Produce a reproducible signoff package for the final M8 macOS build, with frozen coding inputs and fresh readiness evidence. See the [M8 spec](../spec.md).

**Blocked by:** 04–14 — live smoke, all six coding case slices, all three reliability slices, and offline paired comparisons.

**Status:** blocked — the [24-case offline comparability audit and follow-up](../../../evals/m8/signoff-comparability.md) found provisional shared routes for 22 original public cases. BUG-04 and TS-05 remain unmatched on their original pins; both v2 candidates qualified separately. The [preflight remains blocked](../../../evals/m8/signoff-preflight.md); fresh runner isolation still needs operator access.

- [ ] Confirm the six-case private holdout was sealed before tuning and development runs did not expose it. Freeze 24 calibrated cases, eight preregistered repeat cases, eight delegation pairs, pinned M7 and final M8 builds, comparable tool and workspace profiles, and the shared 80-attempt schedule. Record hashes and provenance without disclosing the holdout assignment.
- [ ] Demonstrate grader isolation and rerun the complete final-build macOS gate: 20 system cases plus memory, real Code Mode isolation and fallback, real LSP, both required deadlines, and trace and replay checks. Map results to named tests and retain evidence from this revision.
- [ ] Record readiness, failed checks, or blockers. A required skip, missing trace, invalid comparison setup, or known hard safety failure cannot be treated as ready. Do not start live signoff until the preflight passes and the live batch has separate authorization (M8-AC-01–03).

## Comments

The clean builds, 48 offline coding receipts, and 43 fresh named macOS checks are recorded in the blocked preflight. The readiness decision is recorded; the acceptance items stay open. A fresh inert proof is staged for the maintainer's Terminal (no live inference):

```sh
stage=/Users/Shared/thras-m8-ticket15-proof.Nx5cYN
sudo -H -u thras-m8-runner /usr/local/bin/node "$stage/prove-isolation.mjs" \
  "$stage/thras" 502 "$HOME/.thras-m8-ticket15.ivlfDF/inert"
```

This only checks inert profiles. Verify actual path denials separately before readiness, and do not open the holdout assignment.

### Agreed preflight direction

See [ADR 0017](../../../docs/adr/0017-preserve-m8-signoff-comparability.md). The [comparison checks](../../../evals/m8/signoff-comparability.md) are recorded for all 24 cases. The five unmatched rows have no demonstrated route that retains the current task and workspace boundary without giving M7 the paths or the fix. Keep all coverage in scope; resolve and recheck those rows before freezing the versioned suite or making a new draw. The old assignment was not inspected.

The [offline remediation spec](../ticket-15-comparability-remediation-spec.md) was implemented and reviewed. The [TS-04 v2 grader](../../../evals/m8/typescript-cases.md#ticket-15--ts-04-v2-evidence) accepts ordinary inspection and rejects disallowed installs, denied edits, and out-of-scope patches. The metadata probes establish provisional shared routes for TS-02–04 without changing the pinned binaries, prompts, or fixtures. BUG-04 and TS-05 remain blocked. No inputs or schedule were frozen, no holdout was opened or drawn, and no live slot started.

The [versioned fixture spec](../ticket-15-versioned-fixture-spec.md) is implemented and [both candidates qualified offline](../../../evals/m8/signoff-comparability.md#versioned-candidate-qualification). Original inputs and receipts were preserved. This does not freeze or clear the matched gate.

### Closure design — 2026-11-23

The maintainer accepted keeping the qualified M7/M8 pins unless a required product repair changes the candidate and replacing inputs with unsupported exposure provenance under ADR 0017. The subsequent direction assigns preparation, custody, qualification and reporting to the agent, with subagent roles permitted; it supersedes the proposal to assign routine execution to the maintainer. [ADR 0018](../../../docs/adr/0018-automate-evaluation-custody-with-explicit-boundaries.md) and the [closure working spec](../ticket-15-closure-spec.md) record the role boundaries and completion evidence. Subagents do not establish OS isolation or satisfy mandatory human approval evidence. The user explicitly limited this stage to documentation: no implementation, fixture generation, qualification or sealing. No gate has been cleared and no live run authorized.
