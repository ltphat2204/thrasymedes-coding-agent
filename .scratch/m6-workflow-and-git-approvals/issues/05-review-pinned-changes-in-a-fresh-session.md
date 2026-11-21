# 05: Review pinned changes in a fresh session

**What to build:** Review a completed work unit in a separate read-only session and make its two sets of findings inspectable against the exact evidence reviewed.

**Blocked by:** [02: Protect Git-backed tasks from startup](02-protect-git-backed-tasks-from-startup.md).

**Status:** ready-for-agent

- [ ] A fresh reviewer receives the pinned patch, spec or ticket, project standards, and available verification evidence. It receives neither the implementation transcript nor its approvals.
- [ ] The Tool Broker refuses reviewer mutation through both direct and nested tools; failed attempts have no workspace or Git side effects.
- [ ] The recorded review shows spec compliance and code quality separately, linked to the pinned inputs. It cannot mark a deterministic check as passed or substitute for human acceptance.

**Source:** [M6 spec](../spec.md) · M6-AC-02
