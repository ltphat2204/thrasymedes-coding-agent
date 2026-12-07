# 03: Verify integrated ChatGPT model selection and record acceptance evidence

**What to build:** Establish reproducible offline evidence for the complete signed-in ChatGPT model-picker behavior across initial setup and the provider screen on one production executable. Reconcile the acceptance matrix and retained documentation without treating historical tests, a green aggregate suite or specification approval as live acceptance.

**Blocked by:** 01 — Select a ChatGPT model from a live list during initial setup; 02 — Select a ChatGPT model from a live list in the provider screen.

**Status:** ready-for-agent

## Acceptance criteria

- [ ] Run and reconcile MC-01–MC-07 on the same production executable using real PTYs, deterministic provider responses and fake account/browser adapters. Identify the executable, source revision, platform, commands, results and any missing coverage.
- [ ] Verify both startup entrypoints, successful login and remembered-account selection, plus provider-screen ChatGPT selection. Demonstrate a non-first model chosen from each picker and exact endpoint/account/model provenance.
- [ ] Verify delayed loading and Enter suppression, empty/error, one-request explicit Retry, Back, long lists/resize, cancellation/terminal restoration, late responses and account drift. Fill actual coverage gaps at the highest existing seam rather than duplicating already adequate tests.
- [ ] Independently inspect defaults, credential metadata, journal/session inventory, resource ownership and operation counters. Prove discovery is the only newly automatic operation at picker entry; no browser launch, inference, capability probe, automatic retry, account rotation or model substitution follows.
- [ ] Verify valid saved/explicit routes and mere provider-screen opening remain catalog-free. Preserve direct API-key/custom entry, CLI catalog behavior, route precedence and error handling outside the ChatGPT picker.
- [ ] Verify selection/abandonment has no save/open/repin effects; Complete setup, Save as default and Open new session retain their distinct effects. Regress current-session preservation, resume pins, writer leases and edit/command/Git authority, with no inherited authorization.
- [ ] Verify model labels/provider errors containing secret and control-sequence canaries are safely handled in UI, configuration and journal artifacts. Catalog availability is not described as remote capability verification.
- [ ] Reconcile old hidden-Model-ID and zero-catalog assertions with the new discovery boundary, preserving meaningful no-network tests elsewhere. Clearly distinguish previous evidence from the newly run behavior.
- [ ] Update acceptance and milestone evidence with scenario-level observed outcomes and explicit limits. Do not mark unrun scenarios passed, retroactively pass historical M9 criteria, change the release waiver or open the pilot.
- [ ] No real OpenAI login, catalog call, paid probe, live inference, private evaluation or release is needed or authorized. If a required behavior cannot be demonstrated offline, record the gap rather than manufacturing a pass.

## Traceability

Source: PRD-0002, version 1.0; ADR 0026; all MC-01–MC-07 and their M9.1 mappings. Tickets 01 and 02 each include their own behavioral tests; this ticket supplies integrated evidence, not deferred basic testing. Use the spec's proposed existing production-PTY seam, adding focused adapter coverage only for races that cannot be exercised deterministically there.
