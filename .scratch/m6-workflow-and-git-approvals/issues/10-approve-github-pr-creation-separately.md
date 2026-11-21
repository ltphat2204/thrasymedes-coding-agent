# 10: Approve GitHub PR creation separately

**What to build:** Let a developer review and separately approve a GitHub pull request through `gh`, including when the branch was already published.

**Blocked by:** [02: Protect Git-backed tasks from startup](02-protect-git-backed-tasks-from-startup.md), [03: Pause and resume at alignment](03-pause-and-resume-at-alignment.md).

**Status:** ready-for-agent

- [ ] The proposal shows the exact GitHub repository, base and head branches, pinned head commit, title, and body. Creating or inspecting it opens no PR.
- [ ] An explicit, matching PR approval is required even for an already-published branch. Commit and push approvals cannot be reused, and the PR proposal does not push.
- [ ] Revalidate the target before any remote write. Drift or unavailable confirmation causes refusal; an unknown creation outcome is reported without automatic retry.
- [ ] Verify the approval, remote effect, and refusals with a controlled fixture; do not open a real PR.

**Source:** [M6 spec](../spec.md) · M6-AC-03, M6-AC-06
