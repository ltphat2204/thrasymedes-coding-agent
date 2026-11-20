# 02: Discover and run pinned npm project checks

**What to build:** The agent can request automatically discovered root npm `test`, `build`, and `lint` checks by name. The developer sees exactly what will run and approves each direct execution. The session remembers the original checks rather than silently accepting project changes on resume.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] A new session discovers only the supported checks that exist in the workspace root npm manifest. Discovery starts no process and writes nothing to the repository. The discovered names, exact commands, and script definitions are saved with the session. Other package managers and nested packages are outside scope.
- [ ] Each direct run requests a named check without model-supplied command text or arguments. Its approval shows the exact command and script definition in the trusted disposable workspace. A declined or unavailable approval starts no process.
- [ ] Resume does not rediscover or rerun checks. Refuse a changed saved definition before execution, including a change while approval is pending, and explain that starting a new session will rediscover it.
- [ ] A completed run has an inspectable same-session run ID, recorded status or exit code when available, and bounded output. Existing manual project checks still work without an npm manifest.
- [ ] An offline CLI fixture demonstrates discovery, approval and refusal, persisted command identity, stale-command refusal, new-session rediscovery, and the existing manual-check path.

[Parent spec](../spec.md) · [M2 acceptance criteria](../../../docs/milestones/0003-code-mode.md#acceptance-criteria) · **Covers:** the discovery and direct-execution portion of M2-AC-05.
