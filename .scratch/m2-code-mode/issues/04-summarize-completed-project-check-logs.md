# 04: Summarize completed project-check logs in Code Mode

**What to build:** After a separately approved direct project check completes, a Code Mode script can read its bounded log by run ID and summarize it. Log lookup is a read-only operation, not another way to run a check.

**Blocked by:** [01 — Run and inspect a read-only Code Mode script](01-run-and-inspect-a-read-only-code-mode-script.md) and [02 — Discover and run pinned npm project checks](02-discover-and-run-pinned-npm-project-checks.md).

**Status:** ready-for-agent

- [ ] A script can look up a completed same-session check by run ID, including after resume. The retained output remains bounded and reflects the recorded result, including failures and truncation, rather than inventing a new result.
- [ ] Missing, incomplete, and other-session runs are refused. Allowed and refused nested requests are visible in the trace. Log lookup does not expand access to general historical traces.
- [ ] A deterministic CLI scenario runs one approved direct check, reads its log with Code Mode, and verifies that lookup and resume launch no additional process. Check execution remains unavailable to the script.

[Parent spec](../spec.md) · [M2 acceptance criteria](../../../docs/milestones/0003-code-mode.md#acceptance-criteria) · **Covers:** the same-session log portion of M2-AC-05.
