# Custom Chat coding fixture — offline evidence

Version 1 · Verified (scripted) · [M1 ticket 07](../../.scratch/m1-provider-management/issues/07-custom-endpoint-coding-fixture.md) · [M1-AC-03](../../docs/spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management)

The [CLI subprocess test](../../cmd/thras/custom_coding_test.go) copies the pinned [baseline](page-start.sh) into a disposable workspace. The loopback endpoint requests a source read, then interleaves an edit and a project check across stream chunks with the check index arriving first. The CLI reviews and approves the edit and check separately. The endpoint verifies the corresponding `tool` messages and call IDs before sending its final reply. The [independent verifier](verify.sh) runs outside the workspace without provider credentials and checks the exact file set and three pagination cases; the approved project check is not the acceptance oracle.

## Redacted observation

Reproduce: `go test ./cmd/thras -run '^TestCustom(CodingFixture|Denials|InvalidBatch|ContinuationStops)' -count=1 -v`. All requests are scripted; the transport refuses any other destination. No bearer values, raw transcripts, session IDs, or machine paths are included here.

| Measure | Observed |
| --- | --- |
| Fixture outcome | CLI completed; independent verifier **PASS** |
| Elapsed, one non-race run | CLI 712 ms; verifier 43 ms (local timings, not a benchmark) |
| Model calls / tools / approvals | 3 requests; 3 tool starts and results; 2 approvals granted |
| Changed files | `page-start.sh` only: `(page - 1) * pageSize` |
| Approved project check | Passed (exit 0); process marker recorded exactly one run. Neither provider credential variable was present in its environment. |
| Provider-reported usage | Final response only: 72 input, 8 output, 80 total, 0 cached, 2 reasoning tokens; earlier responses and cache-write count unreported. These are synthetic values, not billed usage. |
| Remaining account quota / budget | `unknown`; no configured provider budget in the fixture. The harness's local model/tool/time caps are not account quota. No cost calculated. |

## Failure review

- **Permission:** Explicit denial of both actions returned two correlated denial results and no starts. The file stayed at baseline and no project-check marker appeared.
- **Protocol:** Conflicting metadata, duplicate IDs, malformed or oversized arguments, oversized indices, and malformed UTF-8 invalidated the whole batch. Neither approval nor dispatch occurred. Raw and JSON-escaped credential echoes (including overwritten values and object keys) were rejected without disclosure or durable pending calls.
- **Interrupted continuation:** EOF mid-call or after `tool_calls` finish without `[DONE]` stopped the turn. A replayed call ID was rejected before it could pollute earlier history. Previously approved effects remained exactly once; there were no new starts, retries, or alternate routes.
- **Limit:** HTTP 429 and an in-stream limit error stopped the selected route after the completed edit and check. These are local observations (`http_429`, `stream_rate_limit_exceeded`), not a budget or remaining quota. Usage already reported before EOF or the in-stream limit remained labeled `provider-reported`. No repeated effects, fallback, or credential disclosure.
- **Red → green:** The original adapter withheld declarations and rejected calls; the first fixture failed before review. Later reds caught missing usage opt-in/provenance, malformed UTF-8 being repaired into a runnable batch, and a repeated ID being persisted before the loop rejected it. The scripted cases and full `go test ./... -count=1` passed after merging the integration tip; the focused suite also passed with `-race`.

This verifies the custom coding and accounting slice only. Pool assignment and saved-route resume are covered by ticket 06. This is not live-provider evidence and does not close M1-AC-04.
