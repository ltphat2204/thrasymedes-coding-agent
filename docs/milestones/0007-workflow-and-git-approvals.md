# M6 — Personalization, adaptive engineering workflow and Git approvals

[ATS milestone](../spec/0001-go-coding-harness/ats.md#m6--personalization-adaptive-engineering-workflow-and-git-approvals)

## Scope

- Consume the [M5](0006-skills-mcp-hooks-and-memory.md) preference snapshot for workflow choices; inspectable `focused|standard|controlled` posture plus optional code engineering phases (grill/spec/tickets/implement/review/QA); fresh ticket/reviewer contexts; two review axes; durable human gates; review/commit proposals, separate push approval and manual PR preparation.

## Acceptance criteria

- trivial task remains direct; multi-ticket feature has clear handoffs; commit cannot include unapproved user changes or proceed after diff drift; noninteractive human gate is resumable.

[ADR-0014](../adr/0014-hand-off-github-pull-request-creation.md) replaces automated PR creation with a read-only preparation and manual handoff. Push approval is unchanged.

See the [shared M0–M7 requirements](README.md).
