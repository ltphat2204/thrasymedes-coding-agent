# 06: Assign new sessions round-robin across custom endpoints

**What to build:** A developer chooses a model alias for an explicitly configured pool of compatible, authorized custom endpoints. New sessions take turns across those endpoints without a manual choice, and each session stays on its assigned model route.

**Blocked by:** [02 — Refresh, sign out, and resume the pinned ChatGPT session](02-resume-the-pinned-chatgpt-session.md), for persisted model routes, and [05 — List and run a model on a custom endpoint](05-run-a-model-on-a-custom-endpoint.md).

**Status:** resolved

Historical slice: [Issue 08](08-select-provider-account-and-model-manually.md) removed round-robin assignment. Current M1 coverage is rejection of legacy pools and resume on the saved concrete route.

- [x] With two compatible custom routes configured, independent `thras` invocations assign new sessions A, B, A and show the resolved endpoint and model without credentials. Concurrent starts serialize assignment; each endpoint receives only its own credential.
- [x] Skip disabled or incompatible members and fail clearly when no eligible route remains. Reject duplicate routes and ChatGPT registrations. Pool members must be authorized for load balancing, not proxies for plan rotation or provider-limit bypass.
- [x] Listing, probing, retries, and resume do not consume another assignment. Changing pool membership or encountering a rate limit cannot move an existing session to another route. A missing pinned route is an error.

[Parent spec](../spec.md) · [ADR-0008](../../../docs/adr/0008-use-chatgpt-plan-for-openai-inference.md) · Covered custom assignment and pinning in the prior revision of [M1-AC-03](../../../docs/spec/0001-go-coding-harness/ats.md#m1--dedicated-provider-management).

## Comments

- Historical CLI subprocess scenarios (before `7d1087c`, in `cmd/thras/custom_pool_test.go`): A/B/A across two loopback origins with the same model ID and separate credentials; eight concurrent starts split four/four while the first inference is blocked. Also exercised catalog listing, direct routes, failed setup and refused redirect, all with no extra assignments. The plan probe uses its separate explicit path and does not open a CLI session; no custom live probe was added.
- Failure review: no authorization, empty/ineligible pools, duplicate aliases/destinations, ChatGPT registrations and shared credentials are rejected before HTTP. Disabled and incompatible slots are skipped. Resume survives alias/default removal; missing, disabled or retargeted pinned endpoints/accounts are refused. HTTP 429 waits one second when requested, clamps an oversized value to five seconds, and stops without retry or fallback; manual resume stays pinned to A and the next new session gets B.
- The pool lock covers cursor read, local header creation and atomic cursor publication only. A crash or write error between header and cursor writes can leave a header without a turn; no inference is started before both writes succeed. The lock is released before inference and approvals. The cooldown is local to the failed request, not an account quota or scheduler.
- Red → green covered unavailable pooling, unknown provider on custom resume, ignored `Retry-After`, duplicate canonical destinations and temporary eligibility changes. Verification: `go test ./... -count=1`, `go test -race ./cmd/thras -run '^TestCustomPool' -count=1`, and `go vet ./...`. No live provider calls; this does not close M1-AC-04.
