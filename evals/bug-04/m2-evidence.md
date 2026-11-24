# M2 acceptance evidence — Code Mode on macOS

**Harness revision:** `67858aa` · **Platform:** macOS 26.6.2 (25G83, Darwin 25.6.0), arm64, cgo enabled · **Toolchain:** Go 1.25.5, Node v22.20.0, Apple Git 2.50.1.

[Milestone](../../docs/milestones/0003-code-mode.md) · [ATS M2](../../docs/spec/0001-go-coding-harness/ats.md#m2--code-mode--macos-safety-vertical-slice) · [Fixture](README.md) · [Worker boundary](../../docs/adr/0009-require-verified-isolation-for-code-mode.md) · [Follow-up live review](m2-live-chatgpt-evidence.md)

## Reproduce

Run on macOS from the harness checkout, with a cgo-capable Go toolchain, Git and Node on `PATH`. No service credentials, package installation in the fixture, or live model call is needed.

```sh
# All deterministic tests, including the real 60-second approval wait.
THRAS_TEST_M2_DEADLINE=1 GORACE=atexit_sleep_ms=0 go test -race -v ./... -count=1
# Verify that lack of cgo keeps direct tools available and never runs source.
CGO_ENABLED=0 go test ./cmd/thras ./internal/infrastructure/codemode -run 'TestCodeModeUnverified|TestUnavailable' -count=1
# Repeat the OS boundary tests against the production CLI executable.
tmp=$(mktemp -d)
go build -o "$tmp/thras" ./cmd/thras
THRAS_TEST_WORKER_EXECUTABLE="$tmp/thras" go test -v ./internal/infrastructure/codemode \
  -run 'TestVerifyIsolation|TestBrokerIPC|TestRejectAmbientDescriptor|TestWorkerAbruptExitClosesIPC' -count=1
```

## Results

| ATS | Observed outcome |
|---|---|
| M2-AC-01 | `TestM2BUG04IndependentGate` prepared fixture v1 at `7fe4d463191f3d68f929ec4194f36838888a152a`. The real CLI, using a scripted Responses transport, ran one saved script. The five nested outcomes were two successful reads, one failed missing-file read, one denied attempt to run a project check, and one approved and applied edit. A **separate** approval ran the direct check (exit 0); the external verifier printed `BUG-04 verifier: PASS`. The provider saw one Code Mode result, not five results. The fourth provider request was a read-only resume; there was no replay. |
| M2-AC-02 | The built worker completed its private pipe challenge after Seatbelt denied ambient file read/write/create, loopback connect/bind and process fork/exec. An inherited extra descriptor was refused. The real CLI automatically offered `code` when verified. Forcing probe failure (and separately building without cgo) left direct reads available, refused a forged `code` invocation and did not save or run guest source. Shell, nested check and Git requests were denied and traced. |
| M2-AC-03 | The escaped result fit the 8 KiB serialized budget with truncation flagged, while the trace retained over 100 KB of nested results. The 26th request was denied and traced without approval or dispatch. Ctrl-C, abrupt worker death during an edit review, unavailable terminal approval, and the real 60-second deadline left the pending edit unapplied. A separate script failed after its first approved edit and a second denied edit; the completed change remained. Same-session reuse created a new trace and requested fresh reviews; foreign reuse was refused. A torn-log snapshot showed the in-flight approved edit as unknown, and resume of its valid prefix reported it without replaying it. |
| M2-AC-04 | `go vet ./...`, the deterministic suite and the production-binary macOS probes are the evidence for this revision. Metrics and failure review are below. No live model trial was run or required. |
| M2-AC-05 | The disposable npm fixture pinned the exact commands and definitions on discovery with no process start or workspace write. Approval, denial and changes during review/on resume were exercised; a new session could rediscover them. An approved failing check produced a bounded, truncated log with exit 7. The script read that log before and after resume, refused missing, incomplete and foreign IDs, and did not start another process. Legacy `THRAS_PROJECT_CHECK` worked with and without discovered checks. |

## Metrics and failure review

The full race-enabled Go suite passed **108 top-level tests**, with no skips or race reports. The pending approval remained unapplied and returned after **61.222 s** on the race-instrumented build (the deadline starts inside the run). All seven independent fixture regression tests passed (`node --test evals/bug-04/regression.test.mjs`); the no-cgo fallback passed and the Linux target cross-built.

The BUG-04 CLI run, independent verification, and read-only resume took **4.176 s** combined under race instrumentation. Four scripted provider requests yielded **202 model-visible result bytes**, **9,525 retained `code.*` journal bytes**, and **3,576 bytes** from `thras trace show`. The byte counts exclude the original call arguments and the separate direct check result. No live-model tokens or charges were incurred.

- The missing-file and forbidden nested check results were deliberate failures (`policy denial` for check execution); neither authorized execution. The independent grader, not the script, established correctness of the pagination fix and unchanged out-of-scope files.
- Cancellation, worker exit and deadline during review left no edit effects. A completed edit before a subsequent script failure was retained. A durable start without a result is explicitly unknown, not a rollback claim.
- `go test -race` adds per-subprocess exit delays by default. Use the command above for the scripted provider fixtures; timing assertions are not latency benchmarks. The custom-route regression fixture now allows the automatically offered `code` declaration without relaxing its required direct tools.
- Evidence is for this macOS build, not for every OS revision. Worker time and IPC are bounded, but the worker has a soft heap target rather than a hard memory quota. Uninterruptible host filesystem I/O can delay journaling and the receipt. Direct project checks run with developer privileges; the pinned npm shell body does not run implicit npm lifecycle hooks or pin the executable dependencies it invokes.
