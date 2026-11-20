# 01: Run and inspect a read-only Code Mode script

**What to build:** On a supported Mac, the CLI automatically offers Code Mode once worker isolation is verified. The agent can run a saved read-only script, receive one bounded result, and give the developer a trace ID to inspect. When isolation cannot be verified, the CLI explains the limitation and continues with direct tools instead of running the script.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] The real CLI offers `code` without an opt-in flag after a verified macOS capability check. Missing or failed verification offers only direct tools and never runs guest source. There is no unsandboxed override.
- [ ] On real macOS, harmless fixtures show that the separate Go worker can reach the Tool Broker over bounded IPC but lacks ambient filesystem, network, process, and credential access. A mock probe does not count as OS evidence.
- [ ] The CLI saves the exact script before execution. A single invocation makes multiple synchronous reads of existing workspace files under the same Tool Broker policy as direct reads. Attempts to use disallowed shell, check execution, or privileged Git tools are denied and traced with no process or Git side effects.
- [ ] The model receives one result capped at 8 KiB, with truncation indicated when applicable. A single CLI command can inspect the source, nested calls, and recorded policy outcomes by trace ID without the provider.
- [ ] The 25-call and 60-second per-script limits stop further actions. A runaway script, worker failure, or cancellation leaves the host alive with an inspectable partial outcome. Demonstrate the slice with deterministic CLI tests.

[Parent spec](../spec.md) · [M2 acceptance criteria](../../../docs/milestones/0003-code-mode.md#acceptance-criteria) · **Covers:** M2-AC-02 and the read-only portions of M2-AC-01/03.
