## Code navigation

- Use Graphify first to find code files and trace implementations or callers. Query `graphify-out/graph.json` when it exists; otherwise build a graph for cross-file questions and use targeted source inspection for localized tasks. Verify graph findings against source.

## Agent skills

### Issue tracker

Implementation tickets and feature working files live as Markdown files under `.scratch/`. See `.agents/issue-tracker.md`.

### Triage labels

Use the five default triage labels. See `.agents/triage-labels.md`.

### Domain docs

Use a single-context layout with a root `GLOSSARY.md` and `docs/adr/`. See `.agents/domain.md`.

## Product and engineering documentation

- Group feature documents in `docs/spec/NNNN-feature-title/`. Start at `0001`, assign the next unused four-digit number, and use a short lowercase, hyphen-separated feature title. Keep the directory name stable across revisions.
- Use `rfc.md` for the proposal, `prd.md` for product goals and outcomes, `srs.md` for system requirements, `sad.md` for software architecture and component boundaries, `fsd.md` for functional behavior and interfaces, and `ats.md` for acceptance scenarios and evidence. Create each file when it is needed.
- Link documents to their sources with relative paths. Map acceptance scenarios to the relevant requirements and behaviors. Track document versions and status inside the files.
- Keep Matt Pocock skill ADRs in the shared `docs/adr/` directory. Link relevant decisions from the feature documents.
- Keep benchmark case data and fixtures in `evals/`. Use the local Markdown tracker for implementation tickets and feature working files.

## Delivery milestones

- Before planning, adding, or updating a milestone, read [the milestone index](docs/milestones/README.md) and the relevant ATS section.
- Give each milestone one numbered Markdown file in `docs/milestones/` using the index's naming convention. Include scope, observable acceptance criteria, and a link to the corresponding ATS section.
- When adding a milestone, update the index. When scope or acceptance criteria change, update the ATS and the milestone file together.
- When a Matt Pocock skill produces a PRD that adds or materially changes a feature or changes the system architecture, record the decision in `docs/adr/` and update the affected milestone as part of the same change. If no milestone covers the work, add one and update the index. Link the PRD, ADR, and milestone.
