# 20: Qualify the BUG and TS cases

**Parent:** [Ticket 15](15-freeze-signoff-inputs-and-verify-final-build.md) · [Closure spec](../ticket-15-closure-spec.md)

**What to build:** Turn the 11 BUG and TS coverage obligations into one reviewed, matched evidence bundle for the exact final inputs.

**Depends on:** [19 — Qualify one private case end to end](19-qualify-one-private-case-end-to-end.md) (complete).

**Status:** wontfix for M8 — deferred to a separately scoped comparative evaluation under [ADR 0020](../../../docs/adr/0020-use-m8-to-diagnose-core-weaknesses.md). Preserve the [scoped GPT reviewer](../ticket-20-gpt-reviewer-spec.md) and synthetic evidence; do not dispatch private inputs for this round.

**Private qualification blocked by:** Verified account/service data controls and a custody-approved release, then fresh independent provenance clearance for the exact 11-case batch.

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

**Real-provider rehearsal: blocked.** The exact launcher ran with synthetic evidence only. The breakdown and raw diagnostics remain in custody. Qualify a different pinned custody-local reviewer against all synthetic scenarios before reopening inputs. No private receipts were added (0/22), and no runner handoff was issued.

**Current decision (supersedes the historical local-only next steps):** The maintainer authorized disclosure to OpenAI of only the approved minimum evidence packet for this ticket, using signed-in GPT, not a local model. See [ADR 0019](../../../docs/adr/0019-scope-gpt-disclosure-for-ticket-20.md) and the [working spec](../ticket-20-gpt-reviewer-spec.md). The exact signed-in GPT route passed the synthetic rehearsal. No real evidence was sent, no runner handoff was issued, and private receipts remain at 0/22.

**Account-control preflight: blocked.** Public guidance confirmed the Sign in with ChatGPT plan route and its `store: false` request requirement, not retention or the selected workspace's actual settings. Opening Data Controls in the available browser redirected to sign-in. The custodian still needs confirmation from the user's signed-in browser for the same registered workspace; follow [Verify the account before release](../../../evals/m8/private-case-qualification.md#verify-the-account-before-release). No private inputs were opened and no real request was made.
