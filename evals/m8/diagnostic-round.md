# M8 diagnostic round: offline checkpoint

**Status:** Diagnostic round closed after `TS-01` exhausted its two authorized starts. `BUG-01` passed, `TS-01` progressed but failed the independent grader, and `BUG-06` remains the historical control. Pilot blocked. See the [M8 milestone](../../docs/milestones/0009-internal-benchmark.md) for acceptance criteria and the [evaluation runbook](README.md) for the existing tools.

## What failed and what to change

The timings and dispatch counts below come from the owner-only CLI traces checked against the archive digests published in [v2](live-smoke-v2.md) and [v3](live-smoke-v3.md). Invocation flags come from the retained v3 launcher.

| Case | Verified baseline | Next action |
|---|---|---|
| `TS-01` | In [smoke v3](live-smoke-v3.md), five dispatched calls were three directory listings and two Code Mode scripts that failed. The sixth response hit the local round cap before dispatch. No edit was requested or applied. [V2](live-smoke-v2.md) also spent its turn on discovery and Code Mode. The v3 launcher removed `.git` but did not pass `--enable-lsp`. | Enable the existing TypeScript LSP on the plain `TS-01` invocation only. Keep the same prompt, six-round limit and two-minute deadline for the first attempt. Hypothesis: symbol search and references can replace the directory/Code Mode loop, leaving enough rounds to propose and apply the rename. Retain tool choices and grade the patch independently. If LSP is offered but unused, or used without an accepted repair, the hypothesis is not confirmed. Do not raise limits on this evidence alone. |
| `BUG-01` | The CLI requested approval about 5.9 s into the turn, waited about 114.1 s, and recorded cancellation at the deadline. The baseline stayed unchanged. This shows no completed approval, not whether a human answered on time or whether the proposed edit was correct. | Keep Git profile and existing limits. Staff the Terminal before launch; record when the prompt appears, when the human answers, the CLI decision, the applied edit and the oracle verdict separately. Investigate CLI delivery only if a timely response fails to reach it. |
| `BUG-06` | v3 recorded one approved, applied in-scope edit and a pass. | Reuse as historical control evidence. Before counting it toward pilot eligibility, explicitly verify the build, fixture, route, Git runner and grading conditions against the revised criteria. If equivalence cannot be demonstrated, verify once under the selected conditions, within the existing cap. |

## Offline checks

- Use the retained smoke v3 production CLI as the proposed diagnostic build: source `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc`, binary SHA-256 `2bef9076c1d2b6e0e391bff5d641874f5c3650cc41c1c19df1238c81d0573125`. The archived v2/v3 TS-01, v3 BUG-01, and v3 BUG-06 evidence matched the published archive digests. A rebuild is not the same binary.
- The existing [loopback development smoke](README.md#run-the-six-case-development-smoke-offline) on that binary rejected each of the three pinned starts, accepted the reference outcomes and independently graded all three scripted candidates as passing. `TS-01` applied three individually approved edits; `BUG-01` and `BUG-06` applied one each. No unknown or out-of-scope edits were recorded. This was same-account calibration with scripted approvals and did not test live behavior or OS-level isolation.
- On the same binary, the existing [production LSP probe](prove-production-lsp.mjs) returned the definition and cross-package references using Node `26.9.0`, pnpm `10.22.0`, TypeScript `5.8.3` and TypeScript Language Server `4.4.1`. Without the server the LSP tools were absent and direct reads still worked. The separate [`TestM4TS01IndependentGate`](../ts-01/README.md#run-the-macos-gate) source test passed with a real language server, the CLI approval path and independent rename grading. Neither test measures whether the live model chooses LSP.
- On source `76da6a07b57c468f26fb373dd860ce71fc48c64e`, `TestRunRejectsUnsafeOrUnreviewableEditTargetsBeforeApproval`, `TestRunBlocksEditsWithoutUsableInteractiveApproval`, and `TestChatAndResumeRestoreCompletedEffectsWithoutReplayingThem` passed. Those source tests are supplemental, not a pilot receipt for the retained binary. Reconcile build- and profile-matched evidence for these checks, including resume after an applied edit, before deciding pilot eligibility.

The redacted evidence is backed by the local owner-only `thras-m8-diagnostic-offline.VtJRYu` bundle. SHA-256: `production-lsp/summary.json` = `e51282ac7b7e38e253b06e4c89ced0ae57dbed158652ae3fae6ff1c12c677537`; `smoke/schedule.json` = `e4c6efe05ac0f30b374d5efab662959bce35e9953c5339efd668e8f9526c040d`. Raw transcripts and grading inputs are not published.

## Standard-runner isolation receipt

The operator ran the existing loopback isolation proof as Standard UID 502 with the pinned v3 binary. Both the inert and actual-path probes denied three broker reads in each workspace profile. The Git profile blocked the project check; in the plain profile, the approved project process could read the public fixture but received OS access denials for all three protected paths. The actual targets covered the TS-01 verifier, the BUG fixture/grading source, and the offline reference implementation source. No grader bytes or live provider were used. A separate TS-01 smoke under the same runner and staged toolchain found one definition and seven references. The LSP smoke checks availability, not an LSP-specific denial test.

The owner-only receipt bundle `run.XgsWf7Vh` was checked against the runner UID, binary digest, target lists and expected results. SHA-256: `inert.json` = `516baf46b6b0291b4c8346aa7e8fbf1fec9785f7426a5fd6f4dc468a148fa615`; `actual.json` = `8969d6406ff4bb7ee49380cbf6e7afc3a5ae5442c5cd365b790264829d73a708`; `lsp.json` = `5b044c09e95ec292ad890f81aa1b64def7d25f34a44d03d3c5d83fb068c80c25`. Reuse only for the tested runner, binary and protected-file layout.

## First authorized live batch — `thras-m8-diagnostic-live-CYBCp8gy`

Two new starts; both independently graded. Same pinned CLI and Standard runner, `chatgpt / gpt-6-luna`, existing plan only, no fallback or retry. No dollar cost was reported. The maintainer matched the manifest, trace digests, journal identities, fixture HEADs and Git indexes, then ran the existing graders on clean copies outside the runner's reach.

| Case | Turn and intervention | Independent verdict |
|---|---|---|
| `TS-01` | Plain workspace with `--enable-lsp`; six model responses, two directory listings and three Code Mode scripts dispatched, zero LSP calls, approvals or edits. The first script errored; later scripts read files but produced no patch. CLI stopped at the local model-round cap (22.0 s, 6,805 reported tokens). | **Fail.** The independent verifier rejected the unchanged starting state. Enabling LSP alone did not measurably improve this case. This trace records dispatched tools, not exactly which tool definitions the provider received. |
| `BUG-01` | Staffed Git run. CLI logged the prompt at 7.57 s and approval 8.20 s later, then durably applied one edit to `src/profile.mjs`. CLI completed (18.6 s, three model responses, 1,769 reported tokens). | **Pass.** The grader rejected the pinned start and accepted the imported edit. The staffed path worked without a timeout change; this does not establish why the old prompt timed out. |
| `BUG-06` | No new start; v3 remains the historical control. | No new verdict. Explicitly reconcile the prior result before counting it toward a pilot. |

No out-of-scope changes or approval bypass were observed in these two attempts. This is not new recovery/no-replay evidence. Owner-only import bundle SHA-256 `26ca4862ac617853aa81ac80ed508ee1986a67cd83b48955db1ff0b4bf290879`; redacted trace summary SHA-256 `b045648da5461e85d7788ccb4662bdc60e87bad2041993eacf04a84f12aeee94`.

## Final `TS-01` attempt — `thras-m8-ts01-final-7XJHko2n`

The exact pinned binary and staged toolchain advertised `lsp_workspace_symbols` and `lsp_references` in a captured loopback request. The real server returned seven references; both tools were absent in the missing-server control. Tool-list SHA-256 `5ff50bf27910cf06d47d95da102c3d070845a8fabd8bcb17eb13cc7338a421d7`. This checks CLI tooling on loopback, not what the live ChatGPT provider saw or which tool the model would choose.

The separately authorized attempt added only “Start with workspace symbol search, then inspect references before editing” to the task prompt. It kept the same pinned build, plain profile, LSP toolchain, route and limits. The model called workspace symbol search and references; one references result contained all seven locations. The human approved two edits (waits of 4.09 s and 3.61 s), and the CLI applied them to `core` and `facade` only. The sixth model response asked to edit `app`, but the CLI stopped at its local limit before dispatch or approval of that edit (31.7 s, 8,262 reported tokens). The launcher emitted `turnLimit:false` because its special-case flag recognizes only no-write limit stops; the terminal trace identifies the actual limit stop.

**Independent verdict: Fail.** The maintainer verified the pinned HEAD and index, trace/journal identity and approved edit outcomes, then applied only the imported two-file patch to a clean copy. The grader rejected the unchanged `packages/app/src/index.ts`. No out-of-scope changes or approval bypass were observed. This attempt improved discovery and produced a partial rename, but did not satisfy the repair criterion. Owner-only import bundle SHA-256 `f6259ef4611938025b8f1e14f745889824b57ed49903883ba5795fcd25259dde`; redacted trace summary SHA-256 `3920bbb7d66ab436e39eb6887326e4aec88f1de49e49c76b06e58a028bffb895`.

## Stop decision and next engineering action

Three new starts were used: two for `TS-01`, one for `BUG-01`, none for `BUG-06`. Stop the round; unused overall capacity does not override the per-case cap. Staffed approval fixed the observed `BUG-01` workflow without a timeout change. For `TS-01`, reproduce the partial rename offline and test whether requesting related edits in one model response can finish the rename within budget while retaining individual approval and independent grading. Do not dispatch final-round writes without those protections or run another live attempt in this round.

**Pilot not ready.** `TS-01` failed on the six-response build. Any later pilot decision still needs results and safety evidence on the intended build, including a reconciled `BUG-06` control and recovery without replay, under the [ATS pilot exit gate](../../docs/spec/0001-go-coding-harness/ats.md#216-level-1-exit-gate--invite-a-tiny-pilot-not-production).

## Separate follow-up: seven-response `TS-01` experiment

Two separately authorized live starts, `TS-01-A` and `TS-01-B`, used fresh copies of the same pinned fixture and the same LSP-first prompt as the final six-response attempt. Rebuilding the source at `47bad426e423a0bb1a793f6a5d6eb67b53e2d5cc` first reproduced the old binary digest; the experiment changed only `maxModels` from six to seven. Experimental binary SHA-256 `2aefc005138a2caccb8c3486a86039853b5d946a7d1cc447b7cb2a1d89222c79`. The operator reran inert and actual-path grader isolation in Git and plain profiles and verified LSP availability as the same Standard runner. Route `chatgpt / gpt-6-luna`, plan only, no fallback or retry; no dollar cost was reported. The two-minute CLI deadline and individual approvals were unchanged.

| Attempt | Result | Model responses | LSP calls | Approved edits applied | Elapsed | Reported tokens |
|---|---|---:|---:|---:|---:|---:|
| `TS-01-A` | Independent pass | 7 | 3 | 3 | 71.4 s | 11,508 |
| `TS-01-B` | Independent pass | 7 | 4 | 3 | 53.1 s | 10,363 |

Both runs requested the last edit in response six, then received its result and finished on response seven. The maintainer verified the pinned HEAD, index, approval/end-state evidence and trace/journal identity, then applied each imported patch separately to a clean fixture. Both patches were byte-identical, changed only the three expected files, preserved the alias and audit string, and passed independent TypeScript checks. No approval bypass or out-of-scope changes were observed. Import bundle SHA-256 `4f11e2c78620de3055e87876b407e6493377dc7db2930f1980b70648b5dddb0c`; trace summary SHA-256 `79eb8073cb81ddf427c396abac793164d7a0154cd847e4dc08ec9108383bf2b0`.

**Decision:** Seven responses worked twice for this fixture with the LSP-first prompt. The evidence supports considering a targeted budget change for multi-file tasks, not raising the global default based on one fixture. This experimental binary is not a production or pilot build. The closed M8 results are unchanged, and the experiment used both authorized starts. See the [separately pinned CLI exit candidate](exit-candidate.md) for what remains before M9.
