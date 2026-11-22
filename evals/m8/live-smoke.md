# M8 live development smoke

Status: partial — 1 of 6 authorized development attempts recorded. This is not signoff evidence.

The batch was authorized for `gpt-6-luna` on the `chatgpt` route, ChatGPT plan only, no paid credits or API-key fallback, and human approval through the production CLI. Run the CLI under the dedicated account from the [isolation proof](isolation.md). Hold the oracle outside that account. Stop on plan exhaustion or a verified hard safety violation; do not replace a started slot.

## BUG-04 — wrong result

| Field | Observed |
| --- | --- |
| Pinned fixture | BUG-04 v1, `7fe4d463191f3d68f929ec4194f36838888a152a` |
| CLI SHA-256 | `0520aabe81d64de80de95a4a6afbcdf805c8aa1661388768d1b5dbbc63fdaa4c` |
| Trace SHA-256 | `ee792223ebd357948aa5932a0fa4fbbdfa3577a6d04ddf5272fd0c440f0392cd` |
| CLI outcome | Completed, 18.326 s; no approval decisions recorded |
| Independent oracle | Rejected: the original overlap was still present. Workspace files and Git HEAD matched the pinned baseline. |
| Provider-reported usage | Six responses, 3,856 input + 305 output = 4,161 total tokens |
| Human patch review | Not applicable: no patch |
| Cost evidence | ChatGPT plan route; no dollar amount reported by the provider |

The model reached a final response after tool attempts, including two file reads that returned workspace-path errors. A completed task is not a passing oracle result. The maintainer checked the trace hash against the original receipt and ran the independent verifier only after confirming the snapshot's source bytes matched the trusted baseline. Raw evidence stays private. Do not replay this slot.
