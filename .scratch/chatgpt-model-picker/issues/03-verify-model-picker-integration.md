# 03: Verify integrated ChatGPT model selection and record acceptance evidence

**What to build:** Establish reproducible offline evidence for the complete signed-in ChatGPT model-picker behavior across initial setup and the provider screen on one production executable. Reconcile the acceptance matrix and retained documentation without treating historical tests, a green aggregate suite or specification approval as live acceptance.

**Blocked by:** 01 — Select a ChatGPT model from a live list during initial setup; 02 — Select a ChatGPT model from a live list in the provider screen.

**Status:** resolved — scoped integrated offline evidence complete; standalone-release catalog/live validation and milestone signoff not claimed.

## Acceptance criteria

- [x] Run and reconcile MC-01–MC-07 on the same production executable using real PTYs, deterministic provider responses and fake account/browser adapters. Identify the executable, source revision, platform, commands, results and any missing coverage.
- [x] Verify both startup entrypoints, successful login and remembered-account selection, plus provider-screen ChatGPT selection. Demonstrate a non-first model chosen from each picker and exact endpoint/account/model provenance.
- [x] Verify delayed loading and Enter suppression, empty/error, one-request explicit Retry, Back, long lists/resize, cancellation/terminal restoration, late responses and account drift. Fill actual coverage gaps at the highest existing seam rather than duplicating already adequate tests.
- [x] Independently inspect defaults, credential metadata, journal/session inventory, resource ownership and operation counters. Prove discovery is the only newly automatic operation at picker entry; no browser launch, inference, capability probe, automatic retry, account rotation or model substitution follows.
- [x] Verify valid saved/explicit routes and mere provider-screen opening remain catalog-free. Preserve direct API-key/custom entry, CLI catalog behavior, route precedence and error handling outside the ChatGPT picker.
- [x] Verify selection/abandonment has no save/open/repin effects; Complete setup, Save as default and Open new session retain their distinct effects. Regress current-session preservation, resume pins, writer leases and edit/command/Git authority, with no inherited authorization.
- [x] Verify model labels/provider errors containing secret and control-sequence canaries are safely handled in UI, configuration and journal artifacts. Catalog availability is not described as remote capability verification.
- [x] Reconcile old hidden-Model-ID and zero-catalog assertions with the new discovery boundary, preserving meaningful no-network tests elsewhere. Clearly distinguish previous evidence from the newly run behavior.
- [x] Update acceptance and milestone evidence with scenario-level observed outcomes and explicit limits. Do not mark unrun scenarios passed, retroactively pass historical M9 criteria, change the release waiver or open the pilot.
- [x] No real OpenAI login, catalog call, paid probe, live inference, private evaluation or release is needed or authorized. If a required behavior cannot be demonstrated offline, record the gap rather than manufacturing a pass.

## Traceability

Source: PRD-0002, version 1.0; ADR 0026; all MC-01–MC-07 and their M9.1 mappings. Tickets 01 and 02 each include their own behavioral tests; this ticket supplies integrated evidence, not deferred basic testing. Use the spec's proposed existing production-PTY seam, adding focused adapter coverage only for races that cannot be exercised deterministically there.

## Answer

[Integrated evidence, MC-01–MC-07 matrix, source review and explicit limits](../evidence/03-integrated-picker.md). Verified clean base `529c26d135d6aee2e9218e924195a4b1ec1e6794`. Full Go suite passed; setup/provider PTYs passed three repetitions on the same compiled test executable; its complete command suite passed from `cmd/thras`. Focused ChatGPT/provider race and unfiltered provider-adapter/session race runs passed. An initial whole-executable run from the wrong working directory failed on fixture/build paths; retained with the corrected passing run, not hidden or called a product fix. Explicit skips are recorded.

No uncovered scoped behavioral defect required a new TDD slice; existing public-seam tests were reused rather than duplicated. Source review checked account locking/renewal/dispatch, result/review/action identity checks, stale picker generation, cancellation/join and sanitization. Security claims are bounded to exercised canaries and source review, not an exhaustive or independent audit.

The user explicitly requested the existing production-entrypoint executable PTY seam. All checked criteria above refer to that **offline scope**: test executable with fake outbound adapters, not a released standalone catalog pass. No live credentials/service calls, private evaluation, paid probe, release or pilot activity. ATS/PRD/tracker/M9.1 evidence updated without marking milestone criteria passed or changing the M9 waiver. Standalone catalog validation, live acceptance, Linux, whole-repository race execution, milestone signoff remain unclaimed. Subsequent independent two-axis review is complete; see [review and fix validation](../evidence/04-review.md).
