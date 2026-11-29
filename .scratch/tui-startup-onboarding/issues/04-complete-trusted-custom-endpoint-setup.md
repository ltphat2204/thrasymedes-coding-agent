# 04: Complete setup for a trusted custom endpoint

**What to build:** Choose an already trusted custom endpoint/account, supply its model choice and use its existing environment credential reference. Complete setup saves that exact default and opens a fresh session, without provisioning destinations or asking for secrets in the TUI.

**Blocked by:** 02 — Complete API setup and safely save a default model route.

**Status:** claimed — `feat/tui-startup-04`

**Traceability:** M9.1-AC-02/03/04/05; START-02/03/04; user stories 10, 16–18, 22–28, 33–34, 36.

- [ ] Production PTYs demonstrate initial selection, Complete setup, durable save and restart reuse of the exact trusted endpoint/account/model, with independent configuration and session-pin evidence.
- [ ] Display non-secret configured choices and credential-reference guidance only. Missing credentials or ambiguous/disabled/unavailable choices keep setup explicit; never offer secret input/storage, authorize an arbitrary endpoint or silently choose another account.
- [ ] Keep existing endpoint-origin/protocol/credential-isolation trust validation and direct-route constraints. Reject unsupported legacy pool selections rather than following members, writing cursors, migrating destructively or falling back.
- [ ] An explicit model identifier remains usable under existing route validation without an automatic catalog request. Local readiness neither contacts the provider nor claims authentication or tool compatibility; any catalog operation remains an explicit existing action.
- [ ] Saving preserves unrelated settings and existing endpoint/account/route aliases, including aliases already referenced elsewhere. Do not repoint another binding merely to store the new default; use ticket 02's safe, preserving, conflict-aware publication.
- [ ] Exercise missing credential, invalid/disabled selection and safe save failure through the TUI, plus deterministic successful ordinary CLI consumption of the saved default. Errors create no phantom session, leak no secret and grant no tool authority; API setup remains compatible.
