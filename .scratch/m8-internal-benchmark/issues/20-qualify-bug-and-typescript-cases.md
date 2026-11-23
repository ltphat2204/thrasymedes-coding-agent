# 20: Qualify the BUG and TS cases

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Turn the 11 BUG and TS coverage obligations into one reviewed, matched evidence bundle for the exact final inputs.

**Depends on:** [19 — Qualify one private case end to end](19-qualify-one-private-case-end-to-end.md) (complete).

**Blocked by:** Fresh independent provenance clearance for the exact 11-case batch.

**Status:** needs-triage — private qualification blocked at custody review

- [ ] Review private source/exposure provenance and retain all BUG and TS coverage. Replace inputs as required by the custody protocol. Reuse the qualified public candidates where appropriate without treating their development receipts as final qualification or proof of holdout eligibility.
- [ ] Resolve fragmented TS-01–04 evidence against the exact final inputs and exercise the required discovery, approvals and actions on both pinned builds in the verified runner boundary. Verify actual private path denials before use.
- [ ] Retain 22 independently graded receipts across the 11 cases and two builds, tied to exact fixture, task, oracle, build and profile digests. Verify each oracle rejects the pinned start and accepts its reference outcome; keep shared budgets and materially comparable access.
- [ ] Report aggregate coverage and reviewed opaque evidence references only. Do not disclose the candidate pool or development complement, freeze the suite, or start live signoff.

## Comments

Offline preparation and independent review covered 11/11 obligations. The reviewer verified the exact input, profile and build bindings, independently reproduced all 33 calibration verdicts (broken and plausible wrong outcomes rejected; references accepted), and replayed 11 standalone route plans. This did not exercise the exact routes through the pinned production CLIs. Opaque review: `r-5801a3f6192dc2bb6d50cec6.json` (SHA-256 `8da5b88d5cc91b7948c454a47a328fde6e3a764f476df77fb9ecf4ec69c59d48`).

**Stop before staging.** The review did not clear exposure provenance and recorded a restricted-output redaction breach. Keep its details in evaluation custody. Determine which inputs were affected, retain the exposure record, and replace and independently recalibrate inputs whose provenance cannot be established. Require a new review bound to the exact batch before staging. Do not infer eligibility from calibration or consult an assignment or complement to resolve exposure.

Both clean archived builds reproduced the published binary digests. Local synthetic launch checks passed on both builds and profiles, including read-only LSP in the plain profile. They ran as the owner, not the Standard runner. Noninteractive access to the Standard runner requires a password, so once custody clears the batch, finish and verify the scoped staffed Terminal handoff. Prove exact-path denial on both builds before staging; then collect and independently grade the exact production CLI attempts, including integrated TS discovery, approvals and edits. There are **0/22** qualification receipts and no private task was staged or run. No freeze, draw or live run occurred.

Repository verification: `go vet ./...`; 362 Go test/subtest passes with the real LSP and deadline checks enabled; 61 maintained Node tests passed. The separate historical M7 negative control still rejected the broken rounding result. These are not private qualification evidence.

The synthetic custody output canary passed (3/3), and clean rebuilds matched both published binary digests. The canary does not establish provenance. The next step is to retain the exposure assessment in custody and obtain a fresh independent decision via the [output and staging gates](../../../evals/m8/private-case-qualification.md#output-and-staging-gates). The coordinator needs only the redacted clearance for the exact 11-case batch, with the batch digest, current review ID and out-of-band receipt digest. Until that clearance is verified, do not stage inputs or issue the runner handoff. Independent qualification receipts: **0 of 22** (two builds per case).

The synthetic 11-case handoff rehearsal now distinguishes provenance clearance from calibration: an exposure marker blocks an otherwise calibrated batch, a clean synthetic batch verifies, and the earlier receipt cannot clear the replacement batch. Raw diagnostics stay in custody in both cases. This exercises the capture and receipt boundary with a deterministic test reviewer; it does not establish a restricted real reviewer context or clear private provenance. Keep private evidence closed until the real reviewer can operate behind that boundary.

The [restricted Ticket 20 launch](../../../evals/m8/private-case-qualification.md#ticket-20-restricted-reviewer-launch) now exercises fresh, tool-free Pi on macOS with synthetic evidence. Clearance, an exposure block, a provider failure, and an invalid report retained their raw streams in custody. Neither failure issued a receipt. A redirect to a second loopback port was denied and also issued no receipt. The synthetic provider is not a provenance reviewer. Keep private inputs closed until a trusted local reviewer provider is verified in custody and this launch passes a synthetic rehearsal there. No private qualification receipts were added (0/22).

**Real-provider rehearsal: blocked.** The installed local Ollama deployment (`llama3:latest`, cloud disabled, loopback-only under the macOS sandbox) ran the exact Pi launcher with synthetic evidence only. The first run failed on non-JSON output. JSON Schema output addressed the transport mismatch; before the prompt was clarified, the model still falsely cleared known exposure. With the revised provenance rule, the complete packet cleared and both negatives blocked, but neither negative returned the required reviewed/calibrated counts. Raw diagnostics stayed in custody. Do not authorize this model for private review. Qualify a different pinned custody-local reviewer against all synthetic scenarios before reopening inputs; 0/22 private receipts and no runner handoff.
