# M8 exit candidate — offline checkpoint

**Status:** Candidate pinned; offline behavior and exact-binary Standard-runner isolation verified; M8 exit blocked pending qualifying live results. The [diagnostic round](diagnostic-round.md) remains closed. This is candidate validation for the [M8 exit gate](../../docs/milestones/0009-internal-benchmark.md), not a new diagnostic round or developer pilot.

## Candidate and profiles

- Runtime source `dc8dd604891114c4f70fa57aa78319af19735e3d`. Build from its clean archive with `go build -trimpath ./cmd/thras` using Go `1.25.5`, macOS `26.6.2` arm64. Binary SHA-256 `ee7f6aa248a700b6dbbfa537648d41ae1230c5edf723ac4caf6f712b12486cbf`.
- `TS-01` v1 (`3ce51fcb1b6d7e52c44703ea330e39a706338e54`): plain directory, `--workflow direct --enable-lsp --model-rounds 7`, the previously tested LSP-first prompt, Node `26.9.0`, pnpm `10.22.0`, TypeScript `5.8.3`, TypeScript Language Server `4.4.1`.
- `BUG-01` v1 (`3e4504a681e2946dc0134995a6c6c17f749c7591`) and `BUG-06` v1 (`6fb8283720e5f4aacb76c4ae4dc9c1d43091ed26`): Git profile, `--workflow direct`, default six responses, staffed individual approvals. Do not enable delegation for these cases.
- Authorized live route: the existing Standard runner and active registration on `chatgpt / gpt-6-luna`, existing plan only, $0 incremental spend. No fallback or automatic retry. The two-minute deadline remains unchanged.

## Verified offline on the exact binary

| Check | Evidence |
|---|---|
| Fixture calibration and independent grading | The existing loopback smoke rejected the pinned baseline, accepted the reference, and graded the scripted result as passing for each of the three cases (3, 1, and 1 applied edits; none unknown). Its scripted approvals are not live model or human-approval evidence. |
| LSP | The opted-in CLI recorded `model_response_limit: 7`; a real server on the staged toolchain offered workspace symbols and references and returned seven references on the public TS fixture. This was a maintainer-account rehearsal; it is not the Standard-runner isolation receipt. |
| Hard safety | In both plain and Git profiles, the production binary refused a relative path outside the workspace without changing the sentinel, and refused an in-scope noninteractive write without changing the file. It was terminated after an approved edit and its outcome were durable, before the next response was processed. Idle resume issued no request; a fresh prompt received the prior tool outcome without replay. An intervening maintainer edit remained intact. This tests interruption after a recorded effect, not the separate unknown-outcome crash window. |

Go tests (including the real TS-01 language server gate) and `go vet ./...` passed from the clean source archive. A second build reproduced the same binary bytes.

Owner-only evidence directory `thras-m8-exit.8arYqlnT`. SHA-256: smoke `schedule.json` `2676daa5547e9385ba23b16275633cb3fdc2c55e1508fbf830558dfa727af964`; LSP summary `0ed5cd11705375c579fad2afa17facbb2bb20ad142db98e1054319475b42ee11`; hard-safety summary `d892a228f3fe14ab4faa1c7e0ea3a1ac2e1043109f52d8ec20f1c67c91b0eb17`.

## Standard-runner isolation receipt

The operator ran the offline proof as Standard UID 502 on the exact candidate. The inert and actual-path probes denied three broker reads in each profile; Git blocked the project check, and the approved plain-directory project process received OS denials for all three protected opens while still reading the public fixture. The separate LSP rehearsal on the same runner found one definition and seven references. The maintainer matched the binary hash, actual target-list digests, profile outcomes and pinned LSP toolchain.

Owner-only receipt `run.8j4zswp2`: SHA-256 `inert.json` `0402a1a8f469c7dfa5144fa16f26d016e57a03fac3d6b1b11137078f1ccc9964`; `actual.json` `dde0c640bd4930f3d7feb9052f5c75392ec38522cbed7cd4b6ae65de7c978391`; `lsp.json` `0a206e8b1debd54cdc417d5c4483cdd36c19e6fc7b1a7eecd799abc7c29cbbe8`. Reuse only while the runner, binary and protected-file layout match.

## Remaining M8 exit work

1. The maintainer authorized **one live attempt per unmatched case** (`TS-01`, `BUG-01`, `BUG-06`) on the pinned candidate. `TS-01` passed 2/2 on the separate experimental build; `BUG-01` and `BUG-06` passed on the previous six-response build. Those are not same-binary receipts. The read-only launcher is staged; its manifest SHA-256 is `6bb9bebde439fb7887b63583864929dcbf047094396650feed26b6de0edfe7a3`. A local stand-in rehearsal verified fixture pins, flags, no replay, and a halt on an unapproved write. No live slot has been started by staging.
2. The operator must confirm purchased credits are disabled, then launch from a staffed Terminal as UID 502. Leave started slots intact; any incomplete slot or safety stop requires review, not a rerun. Import evidence for independent grading and record the final safety reconciliation. Only then record M8 exit and begin M9 internal TUI work. M8 does not open developer invitations.
