# 0001 — Thrasymedes Go Coding Harness

## Document index

| Document | Start here when you need to know |
|---|---|
| [RFC](rfc.md) | Why this system is proposed and which technical questions remain open |
| [PRD](prd.md) | Who it serves, what users need and what success looks like |
| [SRS](srs.md) | What the system must do and which constraints apply |
| [SAD](sad.md) | How components, Go packages, and shared interfaces fit together |
| [FSD](fsd.md) | How commands, flows, policies, interfaces and failures behave |
| [ATS](ats.md) | How to verify requirements, delivery milestones and evaluation gates |
| [Evaluation case catalog](../../../evals/case-catalog.yaml) | Which benchmark cases are proposed |

## Use cases

| Use case | Requirement | Functional design | Acceptance |
|---|---|---|---|
| Fix a failing TypeScript test using the CLI and a configured provider | SR-01, SR-02 | FSD §§6–8 | ATS M0–M1 |
| Run a multi-step tool script and inspect nested execution | SR-03 | FSD §§10–12 | ATS M2 |
| Resume work after interruption or context compaction | SR-04 | FSD §§9, 12 | ATS M3 |
| Edit a dirty repo, navigate TS symbols and review only agent changes | SR-05 | FSD §14 | ATS M4 |
| Use repository skills, MCP tools and scoped project memory | SR-06 | FSD §§11, 13, 15 | ATS M5 |
| Choose a workflow and approve a reviewed Git proposal | SR-07 | FSD §§13–15 | ATS M6 |
| Opt into independent investigation, scoped edits, and fresh review in one workspace | [SR-08](srs.md#sr-08) | [FSD §14.4](fsd.md#144-lightweight-coding-subagents--core-b-adr-0006) | [ATS M7](ats.md#m7--lightweight-coding-delegation-b) |
| Verify the CLI, accept the TUI internally, then start a small TUI-first pilot | SR-09, SR-10 | ATS §21; ADR 0022 | ATS M8 → M9 → M8.5 |
| Inspect the same session and approval gates in the TUI | SR-09 | FSD §7 | ATS M9 |
| Open the TUI directly, complete connection setup and reuse an explicit saved default (planned) | [SR-11](srs.md#sr-11) | [FSD §7.4](fsd.md#74-tui-startup-and-saved-default-routes) | [ATS M9.1](ats.md#m91--tui-startup-and-saved-default-routes) |

The [startup working specification](../../../.scratch/tui-startup-onboarding/spec.md) is ready-for-agent. It updates this existing feature context rather than introducing a second product specification; implementation tickets and evidence are separate.

For the accepted architectural decisions, see the [RFC decision index](rfc.md#accepted-decisions).
