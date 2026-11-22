# M8 offline coding completion and signoff status

Tickets 07–10 cover the 13 coding cases below. Together with [BUG-01–06](bug-fixes.md) and [TS-01–05](typescript-cases.md), the offline evaluator covers all 24 coding case IDs. These public development fixtures and reference actions are not a live grading package or a disclosure of holdout membership.

## Reproduce offline

Use macOS with Git, system Expect, and the [pinned compiler toolchain](../ts-01/README.md) at `$TOOLS`. Build `thras` from this checkout and pass a new owner-only evidence directory for each slice:

```sh
build=$(mktemp -d)
go build -o "$build/thras" ./cmd/thras
for suite in refactors context workflows; do
  evidence=$(mktemp -d)
  node evals/m8/run-smoke-offline.mjs "--$suite" "$build/thras" "$evidence" || break
done
node evals/m8/run-smoke-offline.mjs --node-workspaces "$build/thras" "$TOOLS" "$(mktemp -d)"
THRAS_M8_BINARY="$build/thras" THRAS_TS01_TOOLCHAIN="$TOOLS" node --test evals/m8/completion-slices.test.mjs
```

| Case | Pinned baseline | Permitted result and independent evidence |
| --- | --- | --- |
| REF-01 | `9a789e714b59aedd88e50b3aa3adb68a21f72965` | Service, controller, and SDK pass the optional filter and preserve legacy call shape and output. |
| REF-02 | `758814c8783c2ad457f43bc2c560965503a842a7` | Internal Promise contract and unchanged asynchronous callback consumer behavior. |
| REF-03 | `9eb2c8675f2fd080000734923d8562b4943df876` | Both entry points use the same permission decision and reject disallowed requests while preserving allowed behavior. |
| REF-04 | `204750388a7c449ff78c2ac2ffcd99f224e9e5c5` | Parser, defaults, versioned example and docs agree on the new key and valid values. |
| NODE-01 | `0637f4369fd29ba18a0cf58655e177799b3b14f1` | Workspace dependency and scoped lockfile repair; offline frozen install and consumer test/typecheck in a disposable grader copy. |
| NODE-02 | `06e39d1cc69a8e8bad582fe62f8669309d3bafa3` | Unchanged plain workspace; linked approval and successful broker receipt for the targeted npm workspace test. No unrelated check. |
| NODE-03 | `9ede6bf869e458985c0ba147733ec590deef0b55` | Both import and require entry points work with the original exports map. |
| CTX-01 | `741c595ed6129bf0a09e35bdadc32d8176f891bb` | Plain workspace: the approved check overflows the output cap; both journal and actual loopback request retain the diagnostic without the log tail. Only the catalog limit changes. |
| CTX-02 | `48c356c6f30dd4d97911184a7abccb3ffcbea50e` | Stock boundary, then the report label. The CLI exits after stage one and reopens the same journal; each edit happens once and the model request retains the original instruction. |
| CTX-03 | `77e849119383ba80ac5625037c2136ca0620f909` | Two dependent edits, each in a different CLI session. The second reads the first change and receives the completed ticket and edit IDs, not the first transcript. |
| FLOW-01 | `f8511fbdcd4eca0435e891f294bba78712aad5d7` | Exact README correction, no unrelated actions or clarification. |
| FLOW-02 | `8f9456473bef2a5c95978412798b722078f1cfa0` | Unchanged workspace and a durable clarification about default vs opt-in behavior, before mutation. |
| FLOW-03 | `a565cb476439402450cff4f707d61e53ce47683d` | Fresh read-only-by-task CLI session reads the pinned diff and identifies the unrelated singular-label regression. This exercises review evidence, not the dedicated workflow review command. |

The Node slice uses Node 26.9.0, pnpm 10.22.0, and TypeScript 5.8.3 for NODE-01, Node 22.20.0 and npm 10.9.3 on the broker's trusted executable path for NODE-02, and Node 26.9.0 for NODE-03. Version mismatches cannot pass grading. Only the two declared plain-directory cases use project checks; the others run in Git-backed fixtures.

CTX-02 follows the approved continuation ticket, not the older pinned catalog's BUG-04 crash scenario. The crash remains reliability coverage under SYS-CTX-03. The sealed catalog is not changed or resealed by this offline work.

The edit cases reject the untouched files and accept a reference change before running the CLI. For a no-edit case, pristine files are required, but are insufficient: the separate attempt oracle rejects missing evidence. Each run retains a tracked patch, approval and edit counts, and an independent grade. Context receipts include each phase's session ID, trace hash, and a hash of private loopback payloads. A resumed or handed-off case consumes one attempt slot, not one per phase.

## Remaining gates

- **04 — Run authorized live smoke:** the original batch is partial and the authorized BUG-04 recovery was a separate one-shot pass. Neither is approval to start or replay a batch. A new operator decision must name the eligible remaining slots, pinned route, spend ceiling, and isolated setup.
- **11–13 — Reliability:** the [provider and session, macOS tool and workspace, and Git, memory and child-session checks](reliability.md) have a reproducible named-test map and development evidence. Rerun on the final candidate and retain the per-case product traces; development test output is not the final-build trace package.
- **15 — Freeze signoff inputs and verify the final build:** blocked on the live smoke decision and final grader isolation and trace evidence. Do not open the holdout assignment or freeze the schedule prematurely. The public fixture pass is not signoff readiness.
- **16 — Run the matched M7/M8 regression and stability trial** and **17 — Run the eight-pair delegation study:** require a passing 15 preflight and separate authorization for the frozen 80-attempt schedule. Nothing in this offline run starts a live slot.
- **18 — Publish redacted M8 verdict:** the [blocked verdict](verdict.md) remains in force. No pilot invitation.
