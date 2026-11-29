# 02: Complete API setup and safely save a default model route

**What to build:** Choose the direct OpenAI API route and model using an environment-provided credential, explicitly complete setup, and enter a fresh session only after the default has been saved. The next invocation reuses that exact route through the shared resolver without damaging other configuration.

**Blocked by:** 01 — Open the TUI with pre-session connection setup.

**Status:** ready-for-agent

**Traceability:** M9.1-AC-02/04/05; START-02/04/05; user stories 10–11, 16, 18, 22–28, 38–39.

- [ ] A production PTY demonstrates API setup from missing configuration through explicit provider/account/model selection, successful Complete setup and fresh chat. Independently verify a durable, complete non-secret default before session creation; after restart both TUI entrypoints use the saved endpoint/account/model.
- [ ] Use the environment credential only. Explain the required variable/reference when missing; do not offer secret text input or serialize credential values in route configuration, UI or session output. Credential presence is not remote validation; no automatic provider request occurs.
- [ ] Implement the narrow shared read/assess/save contract with reviewed non-secret selection and expected configuration identity/version. Configuration persistence remains in trusted adapters, not presentation. Safe creation of missing configuration retains ownership, permissions and outside-workspace trust rules.
- [ ] Preserve unrelated and unknown settings, providers, accounts, aliases and routes. Add only the minimum non-secret binding/declarations needed; never repurpose another alias. Ordinary non-overridden CLI route resolution can consume the saved API default while retaining its existing implicit-default behavior and output formats.
- [ ] Focused adapter tests prove atomic/durable publication, expected-version conflict detection, competing saves and missing-file creation races. A conflict requires explicit reload/reselection, not silent overwrite or retry. Reject malformed/oversize documents, unsafe symlink/hardlink/file/ancestor changes, untrusted ownership, permissions and write/publication failures without corrupting other settings.
- [ ] Drive a bounded subset of save failures through the production PTY: stay in setup, show safe actionable failure, report no success and create no session. If save succeeds but session open fails, retain the saved default and report the distinct open failure without rollback, false chat readiness or automatic retry.
- [ ] Disable duplicate Complete submissions and conflicting operations while saving/opening. Setup/default persistence conveys no edit, command or Git authority and stores no auto-write preference; existing shared authorization remains authoritative.
