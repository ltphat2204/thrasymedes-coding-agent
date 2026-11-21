# 11: Prove the M6 exit gate

**What to build:** Run the integrated M6 acceptance scenarios and record independently reproducible evidence against the milestone.

**Blocked by:** [04: Escalate before sensitive edits](04-escalate-before-sensitive-edits.md), [08: Require a ticket commit before the next writer](08-require-a-ticket-commit-before-the-next-writer.md), [09: Approve an exact set of outgoing commits](09-approve-an-exact-set-of-outgoing-commits.md), [10: Approve GitHub PR creation separately](10-approve-github-pr-creation-separately.md).

**Status:** ready-for-agent

- [ ] Drive the real CLI with a scripted provider. Verify a default direct request and a Git-backed feature with two dependent tickets editing the same file; prove restart at a human gate, a fresh read-only review, the blocked next writer, and distinct approved commits.
- [ ] Use an independent verifier to check the final coding result, exact Git history, and preservation of unrelated user changes. Demonstrate separate remote approvals and forbidden or stale actions against controlled fixtures only.
- [ ] Map retained evidence to M6-AC-01 through M6-AC-07. Record the tested revision, toolchain, deterministic suite results, elapsed time, phase transitions, tool and gate outcomes, changed paths, commits, skips, and a failure review.
- [ ] Mark the milestone verified only when its required evidence passes. A skipped scenario or unresolved failure remains visible; no live provider, push or PR is required.

**Source:** [M6 spec](../spec.md) · [ATS M6](../../../docs/spec/0001-go-coding-harness/ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals) · M6-AC-07
