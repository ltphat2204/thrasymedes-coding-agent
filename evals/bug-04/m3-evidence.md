# M3 deterministic acceptance evidence — BUG-04 v1

Environment: Darwin arm64, Go 1.25.5, Node v26.9.0. Fixture revision: `7fe4d463191f3d68f929ec4194f36838888a152a`. The scripted Responses provider was local; no live credentials or provider trial were used. See the [M3 acceptance criteria](../../docs/milestones/0004-context-and-persistence.md#acceptance-criteria) and [independent verifier](verify.mjs).

| Criterion | Deterministic result |
| --- | --- |
| M3-AC-01 | Scripted CLI checks passed for two exact endpoints sharing a model ID, a budget correction on the pinned session, local explanation without inference, the labeled fallback, and a provider context rejection without retry. Compaction tests exercise fitting fallback and bounded attempts. |
| M3-AC-02 | The CLI compacted inside the active BUG-04 turn, retained both user messages and paired recent call/results, and left the journal prefix unchanged. A test-only build overlay stopped the real process after the approved edit landed and before its result append. The test verified the stop, the edit bytes and the durable start, then sent SIGKILL. Idle resume reported an unknown outcome with no inference or journal writes. Fresh-instruction resume restored the checkpoint, did not replay an approval or edit, and passed the independent verifier outside the workspace. A separate CLI test killed an outstanding summary after its durable start, verified the next manual attempt used evidence references and counted as attempt two, and resumed from the resulting checkpoint. |
| M3-AC-03 | The BUG-04 model retrieved its original file read by a checkpoint reference without re-reading it. Separate scripted tests covered pagination, the 4 KiB encoded limit, rejecting foreign references, and excluding saved source/arguments from trace lookup. |
| M3-AC-04 | Scripted CLI tests passed for local publication and inspection, immutable historical check receipts (including unknown and absent outcomes), same-workspace import on the source route despite a changed default, incompatible import refusal, and fresh approvals. |
| M3-AC-05 | The integrated Go suite passed 208 tests across 8 packages; `go vet ./...` passed. The independent Node verifier's regression suite passed all 7 tests. The deterministic gate produced the measurements below and passed the independent verifier. Reproduction requires Go, Node, and local process/terminal support; no new live trial. |

## Reproduce

```sh
go test ./... -count=1
go test ./cmd/thras -run '^TestM3BUG04IndependentGate$' -count=1 -v
```

In the recorded gate run, one tool-free summary attempt created one checkpoint; the hard/soft input limits were 12,464 / 9,348. The attempted coding view shrank from 10,633 to 5,759 estimated input tokens. The summary request was estimated at 2,925. The gate sent seven coding requests and one summary request; the fresh-instruction request was 6,832 estimated tokens and 7,269 wire bytes. The provider reported input tokens 101–108 and 11 output tokens per request. Those figures were scripted, not measurements from a live provider; estimated input and wire bytes are also distinct.

## Failure review

- The first fixture run parsed its version as an integer instead of the fixture's string. The test now compares the declared fixture version and revision explicitly.
- The initial soft limit triggered before the intended recent tail was present. The final script checks both the threshold crossing and which groups were protected.
- On Darwin, Go's BSD `WaitStatus` helper classified the raw SIGSTOP status as “continued.” The gate now matches the `wait4(WUNTRACED)` stop status and independently requires SIGKILL on exit. The normal resume executable is not overlaid.
- Malformed or non-shrinking summaries do not replace the journal or activate a checkpoint; an interrupted attempt counts toward the retry limit. A partial final record is not repaired by resume, and earlier retained traces remain locally inspectable.
