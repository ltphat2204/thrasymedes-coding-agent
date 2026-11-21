# 02: Review agent-only changes

**What to build:** Let the developer distinguish live Git status from the completed, attributable edits of one session, even when staged, unstaged, and untracked user work is present. Record each approved edit privately so it can be reviewed and identified by checkpoint ID.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] `thras git status` reports the live checkout; `thras diff --session ID` reviews only that session's attributable approved edits. Both are local, read-only, provider-free commands. The diff is not computed from `HEAD` or a fresh whole-file comparison.
- [x] Each individually approved direct or Code Mode edit records intent before publication and a durable outcome afterward. Keep bounded exact before/after state, hashes, modes, affected path's staged baseline where applicable, and source event references in the private session journal. `thras checkpoint list --session ID` shows IDs, paths, and status, not raw snapshots; raw snapshots never enter model context or evidence lookup.
- [x] Preserve the index and user files. Exclude pre-existing edits, later user edits, and project-check side effects from the patch. When intervening changes make attribution ambiguous, report the affected path rather than showing a falsely combined patch. A script failure does not hide its individually completed edits.
- [x] An edit interrupted before durable completion is reported as unknown with its affected path and excluded from attribution, even if the expected bytes landed. A restart makes no automatic write and replays no approval.
- [x] Serialize Thrasymedes mutations within the same workspace across sessions and revalidate at publication, without claiming control over external editors. Cover dirty-checkout review, direct and nested edits, interruption, and concurrent mutation attempts at the real CLI seam.

[Parent spec](../spec.md) · **Covers:** M4-AC-01 and edit interruption and mutation serialization in M4-AC-02.

## Comments

- Implemented in `d19f268` and verified at `0a578e7`. See the [exit-gate evidence](../../../evals/ts-01/m4-evidence.md#integrated-deterministic-suite-and-failure-review) for M4-AC-01 and M4-AC-02; evidence committed in `20de15e`.
