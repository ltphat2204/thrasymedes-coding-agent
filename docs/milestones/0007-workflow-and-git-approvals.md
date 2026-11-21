# M6 — Personalization, adaptive engineering workflow and Git approvals

**Status:** Design approved; implementation and acceptance evidence pending.

[PRD](../spec/0001-go-coding-harness/prd.md#product-requirements) · [ATS milestone](../spec/0001-go-coding-harness/ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals) · [Git boundary decision](../adr/0013-enforce-git-approvals-from-task-start.md)

## Scope

- Default adaptive workflow with deterministic, inspectable phase selection and a separate `focused|standard|controlled` posture. Consume structured active choices from the [M5](0006-skills-mcp-hooks-and-memory.md) preference snapshot. An explicit direct override skips optional phases, not policy.
- Serial tickets with fresh implementation and read-only review sessions, separate review axes, durable handoffs, and resumable human gates. In Git-backed workflows, commit by ticket and require the preceding edited ticket's approved commit before another ticket writes. No automatic commit or delegation.
- Enforce Git approval from the start of all Git-backed tasks. Review and commit only attributable changes; separately approve ordinary GitHub HTTPS branch pushes. Prepare GitHub PR details through a read-only `gh` query and hand creation off to the developer.

## Acceptance criteria

- **M6-AC-01:** A trivial request stays direct by default; inspect the routing reasons, posture and preference inputs after restart. Overrides cannot weaken policy.
- **M6-AC-02:** A multi-ticket feature runs serially with fresh contexts, pinned evidence, separate review axes, and no next writer before the preceding edited ticket's approved commit.
- **M6-AC-03:** Alignment, QA and Git gates are inspectable and resumable; the noninteractive wait exits with `WAITING_APPROVAL` and code `3`. A stale or unknown action is not replayed.
- **M6-AC-04:** A ticket commit preserves unrelated user changes, refuses mixed paths and drift, and distinguishes historical checkout checks from exact-tree verification.
- **M6-AC-05:** The broker refuses indirect Git authority it cannot confine, including under the direct override; plain-directory behavior remains available.
- **M6-AC-06:** A push displays all outgoing approved commits and refuses unreviewed commits or destination drift. PR preparation displays the observed head, title, body, and target; creation is manual, including for legacy approvals.
- **M6-AC-07:** Run a scripted CLI coding fixture with independent verification, capture metrics, and record a failure review. Test remote actions against controlled fixtures, not a real push or PR.

[ADR-0014](../adr/0014-hand-off-github-pull-request-creation.md) replaces automated PR creation with a read-only preparation and manual handoff. Push approval is unchanged.

See the [shared M0–M7 requirements](README.md).
