# 03: Review and apply an approved edit

**What to build:** A developer can see the target and exact proposed change, approve or deny it, and receive the observed outcome in the active session. The Tool Broker applies only the reviewed change within the trusted disposable workspace.

**Blocked by:** 02 — Stream a read-only `thras run` session.

**Status:** resolved

- [x] An approved edit changes only the reviewed workspace file, returns a result to the model, and appears in the session with the request, approval, and tool outcome.
- [x] A denial, non-interactive run, or unavailable approval input leaves the file unchanged. An unattended run records the blocked request and exits with a documented status without mixing the prompt into machine-readable output.
- [x] Invalid paths, symlink escapes, and Git metadata are rejected. If the file changes while approval is pending, the edit is refused and the newer contents are preserved.
- [x] Deterministic CLI tests assert approved, denied, unavailable, and stale edit outcomes using both session events and actual file contents. A blocked request is not a reusable approval.

[Parent spec](../spec.md) · Supports M0-AC-01 and M0-AC-02.

## Comments

Resolved by `a71c0cf` with review fixes through `cb0f34c`. See [integration verification](../../../evals/bug-04/m0-evidence.md).
