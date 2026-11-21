# Hand off GitHub pull request creation

Status: Accepted.

GitHub's PR creation API takes branch names, not an atomic expected-head commit. A preflight check alone cannot guarantee that the resulting PR uses the reviewed head. Thrasymedes therefore prepares a handoff with the repository, base and head branches, observed commits, title, and body through a read-only query. The developer checks the head and creates the PR in GitHub.

`pr prepare` does not request a CLI approval because it cannot perform a write. Older approvals cannot enable `pr create`, and an unknown historical outcome requires checking GitHub before opening another PR. The separate approval for pushing an exact set of commits is unchanged.

This narrows the PR portion of [ADR-0005](0005-gate-git-actions-on-reviewed-proposals.md). Acceptance: a controlled adapter observes refs once for preparation; an approved legacy record renders details but cannot contact GitHub or create a PR. See [M6 evidence](../../evals/m6/README.md).
