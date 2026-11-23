# Ticket 20 — Scoped GPT provenance review

**Version:** 1.1 · **Status:** launcher implemented; signed-in synthetic rehearsal passed; real release and private qualification pending

[Ticket 20](issues/20-qualify-bug-and-typescript-cases.md) · [ADR 0019](../../docs/adr/0019-scope-gpt-disclosure-for-ticket-20.md) · [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) · [Acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#ticket-20-gpt-custody-review)

## Problem Statement

The maintainer wants Ticket 20 to use GPT via the existing signed-in ChatGPT account, rather than a local model that did not qualify in rehearsal. GPT runs outside custody: filtering the returned decision does not prevent the input packet from reaching OpenAI. The maintainer explicitly authorized sending a limited real packet for this ticket, not the rest of the evaluation evidence.

## Solution

The evaluation custodian prepares and authorizes a minimum-disclosure review packet for the exact 11 BUG/TS obligations. A fresh, restricted reviewer sends that packet to the selected signed-in GPT route, with controlled output. The coordinator receives a validated decision and receipt metadata only. A synthetic rehearsal on that exact route must pass before any real packet is sent. If the allowed evidence is insufficient, return `blocked`, not a broader disclosure.

## User Stories

1. As the maintainer, I want the independent evidence reviewer to use my selected signed-in GPT account, so that Ticket 20 does not depend on a local model.
2. As the maintainer, I want to authorize only a specific class of real evidence for OpenAI, so that approving the service does not approve export of the whole evaluation store.
3. As the evaluation custodian, I want to verify the exact request before dispatch, so that excluded content cannot be sent through attachments, inherited context, errors, or retry paths.
4. As the evaluation custodian, I want an approved packet tied to the exact 11-case batch, so that a redacted receipt cannot clear different inputs.
5. As the independent evidence reviewer, I want provenance and calibration evidence distinguished, so that valid calibration never clears known exposure or missing evidence.
6. As the coordinator, I want only a validated decision, aggregate counts, and receipt metadata, so that restricted output does not enter my session.
7. As the maintainer, I want failures, account drift, and unverified provider settings to stop the run, so that an unavailable route does not silently fall back or disclose data through another route.
8. As the qualification runner, I want actual-path refusal on both pinned builds to remain a separate gate, so that reviewer clearance does not let me access graders or references.
9. As the maintainer, I want to see the signed-in route pass synthetic positive and negative cases first, so that permission to disclose is not mistaken for proof of readiness.

## Implementation Decisions

- **One explicit disclosure exception.** The selected signed-in OpenAI GPT account and model are for Ticket 20's independent provenance review only. Verify the registration, exact route/model, and applicable account/service data-handling settings before enabling real dispatch; document what is known and stop if approval scope or applicable settings cannot be established. Do not assume signing in implies zero retention, no training, or a particular product tier. Do not use an API key, different account, local model, proxy, or other provider as fallback.
- **Allowlisted packet.** Send only the minimum evidence needed to decide source and exposure provenance for the 11 obligations: opaque case references, relevant source/exposure attestations or flags, and redacted calibration outcomes and bindings where needed to check that calibration pertains to the same inputs. Never send holdout assignments or their complement, raw fixtures/tasks, grader source, reference solutions, raw traces or logs, credentials as packet content, or unreviewed attachments/free-form dumps. Authentication may be used only by the approved transport; it is not reviewer content or report data. If redaction removes necessary evidence, stop.
- **Custody-side release gate.** Assemble from allowlisted reviewed fields, not by copying the private manifest or retrospectively scrubbing a broad dump. Before sending, verify the exact outbound packet against policy and bind its digest to the exact ordered manifest and fixture, task, oracle, build and profile bindings in a custody-only record. Retain the selected route, policy approval and rehearsal evidence for that release. Do not equate opaque hashes with independent proof of eligibility.
- **Restricted context and output.** Fresh independent reviewer context, no general-purpose tools, attachments, automatic context discovery, inherited chat history, or automatic routing. Only the approved request (and required protocol/authentication data) reaches OpenAI. Locally retain raw reviewer output and diagnostics in custody on success and failure. No claim is made that OpenAI holds no copy of transmitted content. Reject malformed/incomplete responses, schema extras, ambiguous keys and mismatched bindings. Expose only `cleared` or `blocked`, the batch digest, reviewed/calibrated counts, and fresh review ID; failures without a valid decision expose only a fixed error and no receipt. The reviewer context supplies the retained receipt digest separately.
- **Unchanged staging gate.** Require independently verified clearance for the exact batch and 11 reviewed/calibrated obligations before issuing a runner handoff; require actual-path denials on both pinned builds before private staging. Keep the 22 qualification receipts, independent oracle checks, matched profiles and budgets, and separate approval prompts unchanged. Preserve historical receipts. A failed rehearsal or blocked/unknown review cannot be used to stage.

## Testing Decisions

Test two existing boundaries: the **custodian-to-reviewer launch** (approved request and visible result) and the **clearance verifier** (whether an exact receipt can authorize the next step). Assert what crosses each boundary; do not test internal parsing helpers directly. Reuse the existing synthetic custody-launch and receipt-gate tests.

- On the exact selected GPT account/model and launch path, rehearse with synthetic-only complete, known-exposure and missing-provenance packets. All 11 calibration records are valid in every packet. Require `cleared`, `blocked`, and `blocked` respectively, each with exact digest and counts of 11 reviewed and 11 calibrated. No local-model substitution.
- At the outbound dispatch boundary, add excluded-field canaries and cases for unapproved account, packet drift, and missing rehearsal: refuse before sending. Verify the provider-visible request contains only the approved packet, instructions, and necessary protocol data. Do not log credentials or headers in evidence.
- At the coordinator boundary, include provider failure and invalid/extra output with canaries; raw diagnostics remain in custody, no valid receipt is issued, and only a fixed error crosses the boundary. Verify a current cleared receipt against its separately supplied digest and refuse blocked, mismatched and stale receipts. An earlier synthetic receipt cannot clear a real batch.

## Out of Scope

No new product provider or coding-agent feature; no local-model deployment, broad private upload, holdout disclosure, reuse of benchmark routes, qualification for other tickets, benchmark schedule freeze/draw, live signoff or pilot authorization. This authorization does not cover a real dispatch without the custody-side release gate.

## Further Notes

The local-only rehearsal is historical evidence about capture and receipt handling; it does not qualify the signed-in route. This exception changes reviewer disclosure, not the coding runner's OS isolation or independent local grading requirements. The signed-in route returned the required decisions and exact counts for all three synthetic packets. No real release was approved or dispatched by that rehearsal. See the [operator runbook](../../evals/m8/private-case-qualification.md#ticket-20-restricted-reviewer-launch).
