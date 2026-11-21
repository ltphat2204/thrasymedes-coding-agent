# M5 deterministic CLI coding fixture

Run from the repository root:

```sh
go test ./cmd/thras -run '^TestM5ExitGate$' -count=1 -v
```

[`TestM5ExitGate`](../../cmd/thras/m5_gate_test.go) copies `baseline/` to a disposable workspace and runs the CLI in a fresh process for each phase. The provider is scripted using the existing Responses transport fixture. The MCP server is a separate real stdio process using the MCP SDK. The task is pinned in `task.txt` and the workspace skill is selected with `--skill release-copy`.

1. Before inventory approval, the selected skill claims to grant approval. The MCP call is refused before it starts, and the edit still prompts independently. The test answers `no` and checks that the file is unchanged.
2. `thras mcp load` presents the helper's command, tool description, and schema for explicit terminal approval. Discovery does not invoke the tool.
3. A fresh CLI process uses the reviewed tool without another MCP prompt, refuses a tool outside that inventory, and presents an independently approved edit. The tool's output drives the proposal. The fixture counts real invocations and checks the durable tool and approval trace.
4. The verifier checks the edited bytes, both untouched fixture files, and runs `greeting.sh` with `/bin/sh` to compare its output to `expected-greeting.txt`, independently of the provider and server.

This fixture makes no network request to a live provider or external MCP service. It covers the scripted stdio coding exit path, not the milestone's standalone HTTP MCP, hooks, docs, preferences, or memory acceptance scenarios.

## Recorded run

- **Tested implementation:** Git tree `afc421c0d5eef2d2f823b5b51680ff9d65ef2db4` based on `cffb7cfb31e61ea914eb1729a3f2caa9004a3fdf`, before adding this evidence. Go 1.25.5 on `darwin/arm64`; Node 26.9.0.
- **Deterministic suite:** `go test -json -count=1 ./...` exited 0 in 114 seconds: 273 passing tests/subtests, 2 skipped, 0 failures. `go vet ./...` passed.
- **Coding fixture:** `TestM5ExitGate` passed in 2.30 seconds. One reviewed stdio call started and completed, two MCP calls were refused before invocation, and one edit was approved and one denied. The independent shell and byte checks passed; both control files remained unchanged.

| Acceptance | Additional evidence |
|---|---|
| M5-AC1 | Scripted CLI tests select workspace guidance from a checkout subdirectory, explain declared conflicts and refuse unsafe skill paths. |
| M5-AC2 | Separate CLI and broker tests exercise HTTP and stdio approval reuse, drift, revocation, and observational hooks. |
| M5-AC3 | CLI opt-in and refusal tests, plus controlled TLS broker tests for public-address filtering, redirects, credentials and response bounds. |
| M5-AC4 | CLI tests cover preference conflicts and policy refusals, plus explicit and stale memory across sessions and workspaces. |

**Failure review:** An intermediate replay test caught the new MCP connection event being rejected as unknown. The journal now validates the event against the originating call without replaying it. A regression test caught restored modification times reactivating stale memory; fingerprints now also depend on the filesystem change time. The final run had no failures. It did not exercise live providers, external MCP servers, the opt-in M2 60-second deadline, or the independent M4 TS-01 gate.
