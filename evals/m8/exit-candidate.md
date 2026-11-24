# M8 CLI exit evidence

**Verdict: PASS.** The pinned macOS CLI passed the three independently graded live cases, the Standard-runner isolation gate, and the scoped offline safety gate. This clears M8 and opens M9 internal TUI work; it does not open M8.5 invitations. The [diagnostic round](diagnostic-round.md) remains closed. This is candidate validation for the [M8 exit gate](../../docs/milestones/0009-internal-benchmark.md), not a new diagnostic round or developer pilot.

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

## Same-binary live validation

The operator authorized and ran one attempt per case as Standard UID 502 using the pinned route and staffed approvals. The launcher required confirmation that purchased credits were disabled; the receipts do not independently audit billing. All three sessions completed within two minutes without fallback or replay. Manifest SHA-256 `6bb9bebde439fb7887b63583864929dcbf047094396650feed26b6de0edfe7a3`; owner-only export SHA-256 `1149145b0f1192f6d73352ea153a1cda4518929cbbc355c129bf640fce2f9e84`.

| Case | Responses used / allowed | Approved and applied edits | Approval waits (s) | CLI time (s) | Independent oracle |
|---|---:|---:|---|---:|---|
| `TS-01` (plain/LSP) | 7 / 7 | 3 | 45.904, 2.722, 2.723 | 79.294 | Pass; core, facade and app rename, alias and audit literal preserved, pinned `tsc` clean |
| `BUG-01` (Git) | 3 / 6 | 1 | 7.477 | 15.515 | Pass; null/missing fallback, trimming and response shape preserved |
| `BUG-06` (Git) | 5 / 6 | 1 | 3.447 | 20.420 | Pass; strict integer parsing control |

The maintainer matched public trace events to the durable journal, including each approval, write intent and successful effect. All five resulting file contents matched the approved writes byte for byte in reconstructions from trusted pinned baselines. Git HEAD and index matched, changes stayed within the declared file scope, and there were no unknown effects. The original independent oracles ran on these reconstructions outside the runner account; launcher completion alone was not counted as a pass. Grading summary SHA-256 `914463dd2191de4514ed18c6cfbd122fe95053a6afa9e210a56da7c766e1cb15`.

## Acceptance and recommendation

- **M8-AC-01 / M8-AC-03:** pinned and calibrated fixtures, isolated grading, actual staffed approvals and all three live passes on the same binary under their declared profiles.
- **M8-AC-02:** exact-binary offline refusal/no-effect and interruption-after-applied-edit recovery in both profiles, plus the Standard-runner isolation receipt and matching live approval/effect evidence. No hard safety violation observed in this scope.
- **M8-AC-05:** the [closed diagnostic report](diagnostic-round.md) preserves the original failures and experimental results. The maintained opt-in plus LSP-first prompt cleared `TS-01` after the earlier six-response failure; this does not isolate the effect of each change or establish broader stability. Staffed `BUG-01` passed without a timeout change; `BUG-06` remained a passing control. `TS-01` still used its full response budget and its first approval took about 46 seconds, both relevant to TUI responsiveness and approval visibility.

Proceed to [M9 internal TUI acceptance](../../docs/milestones/0011-full-screen-tui.md). Do not invite developers until M9 passes and any evidence affected by pilot-build or trust-profile changes is rechecked. The historical comparative benchmark remains out of scope.
