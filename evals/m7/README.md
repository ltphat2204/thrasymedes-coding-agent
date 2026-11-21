# M7: Lightweight delegation scripted gate

This gate exercises the production CLI with a scripted Responses provider against a repository-owned TypeScript fixture. It does not measure a live model, monetary cost, or a speedup over sequential work. This is fixture evidence, not signoff across external TypeScript repositories. See [M7 acceptance scenarios](../../docs/spec/0001-go-coding-harness/ats.md#m7--lightweight-coding-delegation-b).

## Reproduce

On macOS or Linux, with Go 1.25+, Git and Node 22.18+ (native TypeScript stripping):

```sh
go test -v ./cmd/thras -run 'Test.*Delegat|TestM7PinnedTypeScriptGate' -count=1
go vet ./...
THRAS_M7_DEADLINE=1 go test ./...
```

`TestM7PinnedTypeScriptGate` prepares two disposable Git checkouts of the checked-in [TypeScript fixture](baseline/) at `0935d67fc4e478c52a8dfcc0871ac0c386b01542`. Both start clean on `main` with a failing nearest-cent regression (actual 2, expected 3). The independent [verifier](verify.mjs) lives outside the agent workspace, runs the project test directly, and checks the exact revision, refs, index, changed files, and replacement bytes. No dependencies are installed. Its `prepare|before|after` subcommands can also be run directly with a disposable workspace and separate temporary home.

## Observed evidence

Recorded on macOS 26.6.2 (arm64), Go 1.25.5, Apple Git 2.50.1, Node 26.9.0. Timings are observations, not thresholds.

| ATS | Observation |
| --- | --- |
| M7-AC-01 | Ordinary runs did not advertise delegation. Two readers each reached the first request before either could finish; the parent received both results. The standalone read checkout remained clean and unchanged. Four admissions succeeded; a fifth and a three-reader batch were refused. Child model and tool limits were exercised independently. A blocked provider stream reached the real child deadline (45.124 s including CLI startup). Read gate: 401 ms including independent post-run verification. |
| M7-AC-02 | Unadvertised checks and recursive dispatch were denied. Verified Code Mode denied out-of-scope/sensitive edits and a forbidden nested check, while the approved scoped edit succeeded. Forced isolation failure refused Code Mode. |
| M7-AC-03 | An independent CLI's approved edit waited while the writer held its lease between two edits. In the reverse order, a writer admitted behind two explorers reached its model only after the readers released their leases. Separate approval, denial, and unavailable approval behaved differently. The writer owned checkpoints and diffs; the parent did not claim the patch. The verifier observed just `src/cents.ts` changed, unchanged Git state, and a passing project test. Write/review gate: 1.11 s including independent post-run verification. |
| M7-AC-04 | SIGINT stopped an active explorer and a separate waiting writer. SIGKILL interrupted an explorer and a writer stopped after the approved file change but before the result append. Offline inspection showed the unresolved `edit_file` outcome, did not replay the call when the parent reopened, and did not undo the bytes. Missing usage remained unknown. |
| M7-AC-05 | A fresh reviewer received the attributable patch, requirements, standards and explicitly historical verification context, with no parent/writer transcript or approval data. It overlapped an explorer and returned distinct advisory findings. The captured run's input fingerprint was `sha256:6eea5f0bf1e2717c4e084d6ad4e9cd81e36430251a7cc7456a48a02d1be36653` (includes run-specific evidence IDs, so it changes between runs). |
| M7-AC-06 | The independent verifier confirmed the pinned read checkout stayed clean and the pinned write checkout passed its regression after exactly one tracked edit. Each request reported 17 scripted tokens. Reader run: 102 total (parent 34, explorers 34 each). Writer/review run: 119 total (parent 51, writer 34, explorer 17, reviewer 17). Cost remained unknown. |

During implementation, offline inspection initially rejected the new request marker because its payload was `null`; recording a non-null marker and validating it in replay fixed that failure. Remaining limits: the real-time deadline test is opt-in, leases do not constrain external processes, and the recorded Code Mode success applies to the verified macOS worker. This evidence is not a live-provider run or human signoff.
